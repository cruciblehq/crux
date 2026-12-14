package compute

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/cruciblehq/crux/crux/compute/lima"
	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/crux/instances"
	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/file"
)

// Name of the local instance managed by crux.
const localInstanceName = "crux"

// Returns the identifier of the local instance.
func DefaultLocalInstanceID() string {
	return localInstanceName
}

// [Provider] for a single Lima VM on this computer.
//
// Adds crux policy to the [lima] driver: instance enrollment, readiness
// checks, and sessions with cruxd. The instance identifier is always
// [localInstanceName].
type localProvider struct{}

// Imports a machine disk image into the local provider.
//
// When r is an open file, its path is passed to the Lima driver directly.
// Otherwise r is written to a temporary file and that path is passed. The
// file stays until [localProvider.RemoveMachineImage], because CreateInstance
// reads it.
func (p localProvider) ImportMachineImage(ctx context.Context, r io.Reader) (string, error) {
	// The Lima driver reads the image path during a later call to
	// CreateInstance, so this path must remain valid after this returns.
	if f, ok := r.(*os.File); ok {
		return lima.ImportMachineImage(ctx, f.Name())
	}
	name, err := writeTempImage(r)
	if err != nil {
		return "", err
	}
	return lima.ImportMachineImage(ctx, name)
}

// Writes the machine disk image r to a new temporary file and returns its
// path. The file is removed when it cannot be written in full.
func writeTempImage(r io.Reader) (string, error) {
	const description = "cannot import machine image"
	f, err := createTemp("import-*.img")
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Reason("a temporary file for the image could not be created").
			Err()
	}
	_, err = io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", crex.From(crex.Explain(err)).
			Description(description).
			Reason("the image could not be written to a temporary file").
			Err()
	}
	return f.Name(), nil
}

// Removes a previously imported machine image.
//
// Removes the image file if it resides in the local provider's temporary
// directory. Images outside that directory are not removed because they are
// owned by the caller.
func (p localProvider) RemoveMachineImage(ctx context.Context, id string) error {
	return lima.RemoveMachineImage(ctx, id, dirs.Temp())
}

// Creates and starts a new instance from a previously imported machine image.
//
// Returns [ErrInstanceExists] if the Lima VM exists. A record left behind by
// an instance that no longer exists is replaced. The instance boots with
// enrollment data for a new instance record, and this blocks until crux has
// enrolled it and cruxd reports healthy. If the Lima VM cannot be created,
// the new record is removed.
func (p localProvider) CreateInstance(ctx context.Context, img string, info InstanceInfo) (string, error) {
	id := localInstanceName
	state, err := lima.ReadInstanceState(ctx)
	if err != nil {
		return "", err
	}
	if state != lima.StateNotCreated {
		return "", limaError(lima.ErrInstanceExists)
	}
	if err := removeRecord(id); err != nil {
		return "", err
	}
	enrollment, err := createInstanceRecord(id)
	if err != nil {
		return "", err
	}
	if err := lima.CreateInstance(ctx, img, enrollment); err != nil {
		removeRecord(id)
		return "", limaError(err)
	}
	if err := p.waitReady(ctx, id); err != nil {
		return "", err
	}
	return id, nil
}

// Removes the instance, all its persistent state, and its record.
//
// Returns [ErrInstanceNotFound] if the instance does not exist. Its record
// is removed even then.
func (p localProvider) RemoveInstance(ctx context.Context, id string) error {
	err := limaError(lima.RemoveInstance(ctx))
	if err != nil && !errors.Is(err, ErrInstanceNotFound) {
		return err
	}
	if rerr := removeRecord(id); rerr != nil {
		return rerr
	}
	return err
}

// Starts the instance and blocks until it is reachable.
//
// Returns [ErrInstanceNotFound] if the instance does not exist and
// [ErrInstanceStarted] if the Lima VM is already started.
func (p localProvider) StartInstance(ctx context.Context, id string) error {
	if err := lima.StartInstance(ctx); err != nil {
		return limaError(err)
	}
	return p.waitReady(ctx, id)
}

// Stops the instance without removing its persistent state.
//
// Returns [ErrInstanceNotFound] if the instance does not exist and
// [ErrInstanceNotStarted] if the Lima VM is already stopped.
func (p localProvider) StopInstance(ctx context.Context, id string) error {
	return limaError(lima.StopInstance(ctx))
}

// Returns the current state of the instance.
//
// A started Lima VM counts as started only when cruxd answers its health
// check over mutual TLS. Otherwise it counts as stopped.
func (p localProvider) ReadInstanceState(ctx context.Context, id string) (InstanceState, error) {
	state, err := lima.ReadInstanceState(ctx)
	if err != nil {
		return "", err
	}
	if state != lima.StateStarted {
		return limaStateToState(state), nil
	}
	if instanceHealthy(ctx, id, lima.CruxdAddress()) != nil {
		return StateStopped, nil
	}
	return StateStarted, nil
}

// Returns the identifiers of all Lima instances.
func (p localProvider) ListInstances(ctx context.Context) ([]string, error) {
	return lima.ListInstances(ctx)
}

// Executes a command on the instance outside any container.
func (p localProvider) ExecInstance(ctx context.Context, id string, stdout, stderr io.Writer, command string, args ...string) (int, error) {
	return lima.ExecInstance(ctx, stdout, stderr, command, args...)
}

// Opens a session with cruxd on the instance over mutual TLS.
func (p localProvider) ConnectInstance(ctx context.Context, id string) (agent.Agent, error) {
	return connectInstance(ctx, id, lima.CruxdAddress())
}

// Blocks until the instance is enrolled and cruxd reports healthy.
func (p localProvider) waitReady(ctx context.Context, id string) error {
	return waitForInstance(ctx, id, lima.CruxdAddress())
}

// Removes the record of the instance id, if there is one.
func removeRecord(id string) error {
	if err := instances.Remove(dirs.Instances(), id); err != nil && !errors.Is(err, instances.ErrRecordNotFound) {
		return err
	}
	return nil
}

// Adds to an error of Lima the compute sentinel of its failure.
func limaError(err error) error {
	switch {
	case errors.Is(err, lima.ErrInstanceNotFound):
		return crex.From(err).
			Is(ErrInstanceNotFound).
			Err()
	case errors.Is(err, lima.ErrInstanceExists):
		return crex.From(err).
			Is(ErrInstanceExists).
			Err()
	case errors.Is(err, lima.ErrInstanceStarted):
		return crex.From(err).
			Is(ErrInstanceStarted).
			Err()
	case errors.Is(err, lima.ErrInstanceNotStarted):
		return crex.From(err).
			Is(ErrInstanceNotStarted).
			Err()
	case errors.Is(err, lima.ErrMachineImageNotFound):
		return crex.From(err).
			Is(ErrMachineImageNotFound).
			Err()
	default:
		return err
	}
}

// Converts a [lima.InstanceState] value to a [InstanceState].
func limaStateToState(s lima.InstanceState) InstanceState {
	switch s {
	case lima.StateStarted:
		return StateStarted
	case lima.StateStopped:
		return StateStopped
	default:
		return StateNotCreated
	}
}

// Creates a temporary file in the crux temporary directory.
func createTemp(pattern string) (*os.File, error) {
	dir := dirs.Temp()
	if err := os.MkdirAll(dir, file.OwnerDirMode); err != nil {
		return nil, err
	}
	return os.CreateTemp(dir, pattern)
}
