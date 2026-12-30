package containerd

import (
	"context"
	"io"
	"log/slog"
	"syscall"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Executes a command as the container's main process and returns its exit
// code once it exits.
//
// Fails with [agent.ErrInvalidExecRequest] when command or opts is not valid
// ([agent.ExecRequest.Validate]).
func (a *Agent) ExecContainer(ctx context.Context, id agent.ContainerID, stdout, stderr io.Writer, command string, opts agent.ExecOptions) (_ int, err error) {
	defer describe(&err, "failed to execute a command in container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return 0, err
	}
	req := agent.ExecRequest{
		Command: command,
		Options: opts,
	}
	if err := req.Validate(); err != nil {
		return 0, err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return 0, err
	}
	defer release()
	code, err := ctr.exec(ctx, stdout, stderr, command, opts)
	if err != nil {
		return 0, err
	}
	slog.DebugContext(ctx, "command exited",
		"container", id,
		"exit_code", code,
	)
	return code, nil
}

// Runs a command in the container and returns its exit code once it finishes.
//
// The command runs through a shell, opts.Shell or the default one, with the
// container's options and then opts applied ([withCommand]). It is the only
// process in the container: the container starts with it and stops when it
// exits, so nothing is left running between commands. Commands in the same
// container run one at a time. Whatever a command changes in the files stays
// in the container's writable snapshot, so the next command sees it. A command
// that fails, with a nonzero exit code, is a normal result. An error means the
// command could not be run at all, or its exit could not be seen.
func (c *container) exec(ctx context.Context, stdout, stderr io.Writer, command string, opts agent.ExecOptions) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ctx = namespaces.WithNamespace(ctx, c.namespace)
	cmdOpts := commandOptions(c.opts, opts)
	ctn, err := c.newRecord(ctx, newRecordID(), cmdOpts, withCommand(command, cmdOpts.Shell))
	if err != nil {
		return 0, err
	}
	// The snapshot stays; only this command's record goes.
	defer ctn.Delete(context.WithoutCancel(ctx))
	return executeTask(ctx, ctn, stdout, stderr)
}

// Starts a container from its containerd record, sends its output to stdout
// and stderr, waits for it to finish, and returns the exit code.
//
// A nil writer throws that output away. The running task is cleaned up even
// when ctx ends early.
func executeTask(ctx context.Context, ctn containerd.Container, stdout, stderr io.Writer) (int, error) {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	task, err := ctn.NewTask(ctx, cio.NewCreator(cio.WithStreams(nil, stdout, stderr)))
	if err != nil {
		return 0, crex.Wrapf(ErrContainer, err, "the command's process could not be created")
	}
	defer task.Delete(context.WithoutCancel(ctx))
	exitCh, err := task.Wait(context.WithoutCancel(ctx))
	if err != nil {
		return 0, crex.Wrapf(ErrContainer, err, "the command's process could not be waited for")
	}
	if err := task.Start(ctx); err != nil {
		return 0, crex.Wrapf(ErrContainer, err, "the command's process could not be started")
	}

	code, exited, execErr := awaitExit(ctx, task, exitCh)

	// All output must reach the writers before the task is deleted. A task
	// that did not exit still holds its streams open.
	if pio := task.IO(); pio != nil {
		if exited {
			pio.Wait()
		}
		pio.Close()
	}
	return code, execErr
}

// Waits for process to exit and returns its exit code, and whether it exited.
//
// When ctx ends first, the process is killed and waited for, and the context
// error is returned. A process that cannot be killed is left running and
// reported as not exited, so the caller does not wait for its output.
func awaitExit(ctx context.Context, process containerd.Process, exitCh <-chan containerd.ExitStatus) (int, bool, error) {
	select {
	case status := <-exitCh:
		if err := status.Error(); err != nil {
			return 0, true, crex.Wrapf(ErrContainer, err, "the command's process failed")
		}
		return int(status.ExitCode()), true, nil
	case <-ctx.Done():
		if err := process.Kill(context.WithoutCancel(ctx), syscall.SIGKILL); err != nil && !errdefs.IsNotFound(err) {
			return 0, false, crex.Wrapf(ErrContainer, err, "the command's process could not be killed")
		}
		<-exitCh
		return 0, true, crex.Wrapf(ErrContainer, ctx.Err(), "the command's process was killed when the request ended")
	}
}
