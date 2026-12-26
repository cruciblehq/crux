package containerd

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"syscall"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Suffix appended to random IDs when naming the processes of executed commands.
const execIDSuffix = "exec"

// Executes a command in the running container and returns its exit code.
//
// Fails with [agent.ErrInvalidExecRequest] when command or opts is not valid
// ([agent.ExecRequest.Validate]), and [agent.ErrContainerNotRunning] when the
// container is not running.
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

// Executes a command in the container and returns its exit code.
//
// Executes the command as a new process beside the main process, which must
// be running. The command is invoked as "shell -c command" with opts.Shell
// (or the default shell). Changes to the files accumulate in the writable
// snapshot. A nonzero exit code is a normal result. The error is reserved
// for a command that could not be executed or waited on, and wraps
// [agent.ErrContainerNotRunning] when the container is not running.
func (c *container) exec(ctx context.Context, stdout, stderr io.Writer, command string, opts agent.ExecOptions) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.task == nil {
		return 0, crex.Newf(agent.ErrContainerNotRunning, "container %q is not running", c.id)
	}

	ctx = namespaces.WithNamespace(ctx, c.namespace)

	return c.execProcess(ctx, stdout, stderr, command, &opts)
}

// Executes command as a new process in the running task and returns its exit code.
//
// Output streams live to stdout and stderr. A nil writer discards its stream.
// The process is removed even when ctx ends.
func (c *container) execProcess(ctx context.Context, stdout, stderr io.Writer, command string, opts *agent.ExecOptions) (int, error) {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	process, exitCh, err := c.startExec(ctx, cio.NewCreator(cio.WithStreams(nil, stdout, stderr)), command, opts)
	if err != nil {
		return 0, err
	}

	code, exited, execErr := waitExec(ctx, process, exitCh)

	// All output must reach the writers before the process is removed. A
	// process that did not exit still holds its streams open.
	if pio := process.IO(); pio != nil {
		if exited {
			pio.Wait()
		}
		pio.Close()
	}
	_, _ = process.Delete(context.WithoutCancel(ctx))

	return code, execErr
}

// Creates command as a new process in the running task, with its streams from
// creator, and starts it.
//
// Returns the process and the channel its exit status arrives on.
func (c *container) startExec(ctx context.Context, creator cio.Creator, command string, opts *agent.ExecOptions) (containerd.Process, <-chan containerd.ExitStatus, error) {
	spec, err := c.ctr.Spec(ctx)
	if err != nil {
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not get the container's specification")
	}
	proc, err := buildExecProcess(spec, command, opts)
	if err != nil {
		return nil, nil, err
	}
	execID := fmt.Sprintf("%s-%s", rand.Text(), execIDSuffix)
	process, err := c.task.Exec(ctx, execID, proc, creator)
	if err != nil {
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not create the command's process")
	}
	exitCh, err := process.Wait(ctx)
	if err != nil {
		_, _ = process.Delete(context.WithoutCancel(ctx))
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not wait for the command's process")
	}
	if err := process.Start(ctx); err != nil {
		_, _ = process.Delete(context.WithoutCancel(ctx))
		return nil, nil, crex.Wrapf(ErrContainer, err, "could not start the command's process")
	}
	return process, exitCh, nil
}

// Waits for process to exit and returns its exit code, and whether it exited.
//
// When ctx ends first, the process is killed and waited for, and the context
// error is returned. A process that cannot be killed is left running and
// reported as not exited, so the caller does not wait for its output.
func waitExec(ctx context.Context, process containerd.Process, exitCh <-chan containerd.ExitStatus) (int, bool, error) {
	select {
	case status := <-exitCh:
		if err := status.Error(); err != nil {
			return 0, true, crex.Wrapf(ErrContainer, err, "the command's process failed")
		}
		return int(status.ExitCode()), true, nil
	case <-ctx.Done():
		if err := process.Kill(context.WithoutCancel(ctx), syscall.SIGKILL); err != nil && !errdefs.IsNotFound(err) {
			return 0, false, crex.Wrapf(ErrContainer, err, "could not kill the command's process")
		}
		<-exitCh
		return 0, true, crex.Wrapf(ErrContainer, ctx.Err(), "the command's process was killed when the request ended")
	}
}
