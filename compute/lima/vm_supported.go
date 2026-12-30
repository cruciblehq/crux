//go:build darwin || linux

package lima

import (
	"context"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/cruciblehq/crux/crex"
)

// Interface on this computer that Lima forwards the VM's ports to.
const forwardHost = "127.0.0.1"

// Messages shared by the VM's failures.
const (
	descStartLocalEnvironment = "failed to start local environment"
	recoveryRecreateVM        = "Recreate the local virtual machine, then try again."
)

// Creates and starts the instance from the given machine disk image.
//
// imageID is the local filesystem path to a QCOW2 disk image, as returned by
// [ImportMachineImage]. userData is written into the VM at [UserDataPath] on
// every boot, and must be UTF-8 text. Each port in ports is forwarded to the
// same port on this computer ([Address]). Returns [ErrInstanceExists] if the
// instance already exists, and [ErrInvalidUserData] if userData is not text.
func (v *VM) CreateInstance(ctx context.Context, imageID string, userData []byte, ports []int) error {
	if !utf8.Valid(userData) {
		return crex.Newf(ErrInvalidUserData, "the user data is not UTF-8 text")
	}
	if err := v.ensureLima(ctx); err != nil {
		return err
	}
	if v.readInstanceState(ctx) != StateNotCreated {
		return ErrInstanceExists
	}
	return v.createAndStartInstance(ctx, imageID, userData, ports)
}

// Starts the VM.
//
// Returns [ErrInstanceNotFound] if the VM has not been created, and
// [ErrInstanceRunning] if it is already running.
func (v *VM) StartInstance(ctx context.Context) error {
	switch v.readInstanceState(ctx) {
	case StateNotCreated:
		return ErrInstanceNotFound
	case StateRunning:
		return ErrInstanceRunning
	}

	if err := v.limactlExecNoTTY(ctx, "start", limaInstanceName); err != nil {
		return crex.From(err).
			Description(descStartLocalEnvironment).
			Reason("the local virtual machine did not start").
			Recovery(recoveryRecreateVM).
			Err()
	}
	return nil
}

// Stops the VM.
//
// Returns [ErrInstanceNotFound] if the VM has not been created, and
// [ErrInstanceNotRunning] if it is already stopped. limactl stop sends a
// graceful shutdown signal to the guest, giving containerd a chance to clean
// up before the VM halts.
func (v *VM) StopInstance(ctx context.Context) error {
	switch v.readInstanceState(ctx) {
	case StateNotCreated:
		return ErrInstanceNotFound
	case StateStopped:
		return ErrInstanceNotRunning
	}

	if err := v.limactlExec(ctx, "stop", limaInstanceName); err != nil {
		return crex.From(err).
			Description("failed to stop local environment").
			Reason("the local virtual machine did not stop").
			Recovery(recoveryRecreateVM).
			Err()
	}
	return nil
}

// Deletes the VM and its disk images.
//
// A running VM is stopped first. After this, the VM no longer appears in
// limactl list and all resources it consumed are freed. Blocks until cleanup
// is complete. Returns [ErrInstanceNotFound] if the VM does not exist.
func (v *VM) DeleteInstance(ctx context.Context) error {
	if v.readInstanceState(ctx) == StateNotCreated {
		return ErrInstanceNotFound
	}

	if err := v.limactlExec(ctx, "delete", "--force", limaInstanceName); err != nil {
		return crex.From(err).
			Description("failed to delete the local environment").
			Reason("the local virtual machine could not be deleted").
			Recovery("Stop the local virtual machine, then try again.").
			Err()
	}
	return nil
}

// Returns the VM's current state.
//
// Reports only whether the VM is running. Whether cruxd is reachable is
// checked by the caller over mutual TLS.
func (v *VM) ReadInstanceState(ctx context.Context) (InstanceState, error) {
	return v.readInstanceState(ctx), nil
}

// Executes a command inside the VM.
//
// Used for setup and teardown tasks that must happen in the VM. The output is
// streamed to stdout and stderr as it is produced. Returns the exit code and
// a nil error when the process exits, whatever the exit code. Returns a
// non-nil error only if the command could not be started or the context was
// cancelled before the process completed.
func (v *VM) ExecInstance(ctx context.Context, stdout, stderr io.Writer, command string, args ...string) (int, error) {
	return v.limaGuestExec(ctx, stdout, stderr, command, args...)
}

// Lists the Lima instances.
func (v *VM) ListInstances(ctx context.Context) ([]string, error) {
	return v.limaList(ctx)
}

// Returns the host on this computer where the VM's forwarded ports are reachable.
func Address() string {
	return forwardHost
}

// Creates the Lima instance from the given disk image and starts it.
//
// Lima 2.x create does not start the instance, so an explicit start call is
// required. imagePath is the local filesystem path to a QCOW2 disk image.
// userData and ports go into the VM configuration. Returns once the VM is
// running.
func (v *VM) createAndStartInstance(ctx context.Context, imagePath string, userData []byte, ports []int) error {
	const description = "failed to create the local environment"

	configPath, err := v.generateLimaConfig(imagePath, userData, ports)
	if err != nil {
		return err
	}

	if err := v.limactlExecNoTTY(ctx, "create", fmt.Sprintf("--name=%s", limaInstanceName), configPath); err != nil {
		return crex.From(err).
			Description(description).
			Reason("the local virtual machine could not be created").
			Err()
	}

	if err := v.limactlExecNoTTY(ctx, "start", limaInstanceName); err != nil {
		return crex.From(err).
			Description(descStartLocalEnvironment).
			Reason("the local virtual machine did not start").
			Recovery(recoveryRecreateVM).
			Err()
	}

	return nil
}

// Returns the VM's current state.
//
// Maps the state string limactl reports to an [InstanceState]. If the
// instance does not exist or cannot be reached, returns [StateNotCreated].
func (v *VM) readInstanceState(ctx context.Context) InstanceState {
	switch v.limaInstanceState(ctx) {
	case limaStateRunning:
		return StateRunning
	case limaStateStopped:
		return StateStopped
	default:
		return StateNotCreated
	}
}
