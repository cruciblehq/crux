package compute

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/cruciblehq/crux/compute/lima"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Name of the local instance managed by crux.
const localInstanceName = "crux"

// Returns the identifier of the local instance.
func DefaultLocalInstanceID() string {
	return localInstanceName
}

// [Provider] for a single Lima VM on this computer.
//
// The instance identifier is always [localInstanceName].
type localProvider struct {
	vm      *lima.VM // The Lima VM of the instance.
	tempDir string   // Directory of imported machine images written from a stream.
}

// Returns the provider of the local instance.
//
// Lima is installed in limaDir and keeps the VM in limaHome. Machine images
// that do not come from a file are written to tempDir until they are removed.
// All three must be absolute paths, and are created when needed. Fails with
// [ErrInvalidDirectory] when one is not.
func NewLocalProvider(limaDir, limaHome, tempDir string) (Provider, error) {
	vm, err := lima.New(limaDir, limaHome)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidDirectory, err)
	}
	if !filepath.IsAbs(tempDir) {
		return nil, crex.Newf(ErrInvalidDirectory, "the temporary directory %q is not an absolute path", tempDir)
	}
	return &localProvider{
		vm:      vm,
		tempDir: tempDir,
	}, nil
}

// Imports a machine disk image into the local provider.
//
// When r is an open file, its path is passed to the Lima driver directly.
// Otherwise r is written to a temporary file and that path is passed. The
// file stays until [localProvider.RemoveMachineImage], because CreateInstance
// reads it.
func (p *localProvider) ImportMachineImage(ctx context.Context, r io.Reader) (string, error) {
	// The Lima driver reads the image path during a later call to
	// CreateInstance, so this path must remain valid after this returns.
	if f, ok := r.(*os.File); ok {
		return lima.ImportMachineImage(ctx, f.Name())
	}
	name, err := p.writeTempImage(r)
	if err != nil {
		return "", err
	}
	return lima.ImportMachineImage(ctx, name)
}

// Writes the machine disk image r to a new temporary file and returns its
// path. The file is removed when it cannot be written in full.
func (p *localProvider) writeTempImage(r io.Reader) (string, error) {
	const description = "cannot import machine image"
	f, err := p.createTemp("import-*.img")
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
func (p *localProvider) RemoveMachineImage(ctx context.Context, id string) error {
	return lima.RemoveMachineImage(ctx, id, p.tempDir)
}

// Creates and starts a new instance from a previously imported machine image.
//
// The VM gets the user data and the ports of info, and this returns once it
// runs. Returns [ErrInstanceExists] if the Lima VM exists, and
// [ErrInvalidInstanceInfo] if the user data is not UTF-8 text.
func (p *localProvider) CreateInstance(ctx context.Context, img string, info InstanceInfo) (string, error) {
	if err := p.vm.CreateInstance(ctx, img, info.UserData, info.Ports); err != nil {
		return "", limaError(err)
	}
	return localInstanceName, nil
}

// Removes the instance and all its persistent state.
//
// Returns [ErrInstanceNotFound] if the instance does not exist.
func (p *localProvider) RemoveInstance(ctx context.Context, id string) error {
	return limaError(p.vm.RemoveInstance(ctx))
}

// Starts the instance and blocks until it runs.
//
// Returns [ErrInstanceNotFound] if the instance does not exist and
// [ErrInstanceStarted] if the Lima VM is already started.
func (p *localProvider) StartInstance(ctx context.Context, id string) error {
	return limaError(p.vm.StartInstance(ctx))
}

// Stops the instance without removing its persistent state.
//
// Returns [ErrInstanceNotFound] if the instance does not exist and
// [ErrInstanceNotStarted] if the Lima VM is already stopped.
func (p *localProvider) StopInstance(ctx context.Context, id string) error {
	return limaError(p.vm.StopInstance(ctx))
}

// Returns the current state of the instance.
func (p *localProvider) ReadInstanceState(ctx context.Context, id string) (InstanceState, error) {
	state, err := p.vm.ReadInstanceState(ctx)
	if err != nil {
		return "", err
	}
	return limaStateToState(state), nil
}

// Returns the identifiers of all Lima instances.
func (p *localProvider) ListInstances(ctx context.Context) ([]string, error) {
	return p.vm.ListInstances(ctx)
}

// Executes a command on the instance outside any container.
func (p *localProvider) ExecInstance(ctx context.Context, id string, stdout, stderr io.Writer, command string, args ...string) (int, error) {
	return p.vm.ExecInstance(ctx, stdout, stderr, command, args...)
}

// Returns the host on this computer where the ports of the instance are
// forwarded.
//
// Returns [ErrInstanceNotFound] if the instance does not exist.
func (p *localProvider) InstanceAddress(ctx context.Context, id string) (string, error) {
	state, err := p.vm.ReadInstanceState(ctx)
	if err != nil {
		return "", err
	}
	if state == lima.StateNotCreated {
		return "", limaError(lima.ErrInstanceNotFound)
	}
	return lima.Address(), nil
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
	case errors.Is(err, lima.ErrInvalidUserData):
		return crex.From(err).
			Is(ErrInvalidInstanceInfo).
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

// Creates a temporary file in the temporary directory of p.
func (p *localProvider) createTemp(pattern string) (*os.File, error) {
	if err := os.MkdirAll(p.tempDir, xos.OwnerDirMode); err != nil {
		return nil, err
	}
	return os.CreateTemp(p.tempDir, pattern)
}
