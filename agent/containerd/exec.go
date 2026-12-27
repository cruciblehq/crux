package containerd

import (
	"context"
	"io"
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
	defer describe(&err, "cannot execute a command in container %s", id)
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
	return ctr.exec(ctx, stdout, stderr, command, opts)
}

// Executes command as the container's main process and returns its exit code
// once it exits.
//
// The command is invoked as "shell -c command" with opts.Shell (or the
// default shell), and opts apply over the container's options ([withCommand]).
// The container runs only while the command does, and commands execute one at
// a time. Changes to the files accumulate in the writable snapshot. A nonzero
// exit code is a normal result. The error is reserved for a command that could
// not be executed or waited on.
func (c *container) exec(ctx context.Context, stdout, stderr io.Writer, command string, opts agent.ExecOptions) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ctx = namespaces.WithNamespace(ctx, c.namespace)
	ctn, err := c.newRecord(ctx, newRecordID(), withCommand(command, opts))
	if err != nil {
		return 0, err
	}
	// The snapshot stays; only the record of this command goes.
	defer ctn.Delete(context.WithoutCancel(ctx))
	return executeTask(ctx, ctn, stdout, stderr)
}

// Creates and starts the main task of container record ctn, with its output
// going to stdout and stderr, waits for it to exit, and returns its exit code.
//
// A nil writer discards its stream. The task is removed even when ctx ends.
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

	// All output must reach the writers before the task is removed. A task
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
