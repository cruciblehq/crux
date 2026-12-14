//go:build darwin || linux

package lima

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/crex"
)

// Interface on this computer that Lima forwards cruxd's port to.
const cruxdHost = "127.0.0.1"

// Messages shared by failures of the VM.
const (
	descStartLocalEnvironment = "cannot start local environment"
	recoveryRecreateVM        = "Recreate the local virtual machine, then try again."
)

// Creates and starts the instance from the given machine disk image.
//
// imageID is the local filesystem path to a QCOW2 disk image, as returned by
// [ImportMachineImage]. enrollment is written into the VM so cruxd can enroll.
// Returns [ErrInstanceExists] if the instance already exists.
func CreateInstance(ctx context.Context, imageID string, enrollment []byte) error {
	if err := ensureLima(ctx); err != nil {
		return err
	}
	if readInstanceState(ctx) != StateNotCreated {
		return ErrInstanceExists
	}
	return createAndStartInstance(ctx, imageID, enrollment)
}

// Starts the VM.
//
// Returns [ErrInstanceNotFound] if the VM has not been created, and
// [ErrInstanceStarted] if it is already started.
func StartInstance(ctx context.Context) error {
	switch readInstanceState(ctx) {
	case StateNotCreated:
		return ErrInstanceNotFound
	case StateStarted:
		return ErrInstanceStarted
	}

	if err := limactlExecNoTTY(ctx, "start", limaInstanceName); err != nil {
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
// [ErrInstanceNotStarted] if it is already stopped. limactl stop sends a
// graceful shutdown signal to the guest, giving containerd a chance to clean
// up before the VM halts.
func StopInstance(ctx context.Context) error {
	switch readInstanceState(ctx) {
	case StateNotCreated:
		return ErrInstanceNotFound
	case StateStopped:
		return ErrInstanceNotStarted
	}

	if err := limactlExec(ctx, "stop", limaInstanceName); err != nil {
		return crex.From(err).
			Description("cannot stop local environment").
			Reason("the local virtual machine did not stop").
			Recovery(recoveryRecreateVM).
			Err()
	}
	return nil
}

// Removes the VM and its disk images.
//
// A started VM is stopped first. After this, the VM no longer appears in
// limactl list and all resources it consumed are freed. Blocks until cleanup
// is complete. Returns [ErrInstanceNotFound] if the VM does not exist.
func RemoveInstance(ctx context.Context) error {
	if readInstanceState(ctx) == StateNotCreated {
		return ErrInstanceNotFound
	}

	if err := limactlExec(ctx, "delete", "--force", limaInstanceName); err != nil {
		return crex.From(err).
			Description("cannot remove local environment").
			Reason("the local virtual machine could not be removed").
			Recovery("Stop the local virtual machine, then try again.").
			Err()
	}
	return nil
}

// Returns the current state of the VM.
//
// Reports only whether the VM is started. Whether cruxd is reachable is
// checked by the caller over mutual TLS.
func ReadInstanceState(ctx context.Context) (InstanceState, error) {
	return readInstanceState(ctx), nil
}

// Executes a command inside the VM.
//
// Used for setup and teardown tasks that must happen in the VM. The output is
// streamed to stdout and stderr as it is produced. Returns the exit code and
// a nil error when the process exits, whatever the exit code. Returns a
// non-nil error only if the command could not be started or the context was
// cancelled before the process completed.
func ExecInstance(ctx context.Context, stdout, stderr io.Writer, command string, args ...string) (int, error) {
	return limaGuestExec(ctx, stdout, stderr, command, args...)
}

// Lists the Lima instances.
func ListInstances(ctx context.Context) ([]string, error) {
	return limaList(ctx)
}

// Returns the address on this computer where cruxd in the VM is reachable.
func CruxdAddress() string {
	return net.JoinHostPort(cruxdHost, strconv.Itoa(agent.DefaultPort))
}

// Creates the Lima instance from the given disk image and starts it.
//
// Lima 2.x create does not start the instance, so an explicit start call is
// required. imagePath is the local filesystem path to a QCOW2 disk image.
// enrollment is written into the VM config. Returns once the VM is started,
// before cruxd is enrolled.
func createAndStartInstance(ctx context.Context, imagePath string, enrollment []byte) error {
	const description = "cannot create local environment"

	configPath, err := generateLimaConfig(imagePath, enrollment)
	if err != nil {
		return err
	}

	if err := limactlExecNoTTY(ctx, "create", fmt.Sprintf("--name=%s", limaInstanceName), configPath); err != nil {
		return crex.From(err).
			Description(description).
			Reason("the local virtual machine could not be created").
			Err()
	}

	if err := limactlExecNoTTY(ctx, "start", limaInstanceName); err != nil {
		return crex.From(err).
			Description(descStartLocalEnvironment).
			Reason("the local virtual machine did not start").
			Recovery(recoveryRecreateVM).
			Err()
	}

	return nil
}

// Returns the current state of the VM.
//
// Maps the state string limactl reports to an [InstanceState]. If the
// instance does not exist or cannot be reached, returns [StateNotCreated].
func readInstanceState(ctx context.Context) InstanceState {
	switch limaInstanceState(ctx) {
	case limaStateRunning:
		return StateStarted
	case limaStateStopped:
		return StateStopped
	default:
		return StateNotCreated
	}
}
