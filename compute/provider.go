package compute

import (
	"context"
	"io"
)

// Name of an infrastructure provider, as the user names it.
type ProviderName string

const (

	// A VM on this computer, run by Lima.
	//
	// The local provider lets the local environment resemble production with
	// no external dependencies. Intended for development.
	Local ProviderName = "local"
)

// What an instance is created with.
//
// Each provider maps the sizing to its native instance type. The local
// provider uses fixed resources and ignores the sizing fields.
type InstanceInfo struct {
	CPUs     int    // Minimum virtual CPUs required; zero means no minimum.
	Memory   int    // Minimum memory in GiB required; zero means no minimum.
	Disk     int    // Minimum disk size in GiB required; zero means no minimum.
	UserData []byte // Text the instance can read when it boots; the provider passes it on unread.
	Ports    []int  // Ports of the instance that must be reachable from this computer.
}

// Creates and runs instances on one infrastructure provider.
//
// The local provider runs a single Lima VM on this computer. Cloud providers
// would manage instances on their platforms. Every lifecycle method blocks
// until the instance reaches the expected state. If it does not get there,
// partial changes are reverted and an error is returned. Cancelling ctx stops
// the operation in flight and reverts partial state. Instances are addressed
// by the identifiers that CreateInstance returns, which are unique and never
// change.
type Provider interface {

	// Imports a machine disk image into the provider and returns an opaque image ID.
	//
	// r must hold a disk image in the format the provider expects. The local
	// provider expects a qcow2 image. The returned ID is passed to
	// CreateInstance. The provider may check the image and return an error if
	// the checks fail.
	ImportMachineImage(ctx context.Context, r io.Reader) (string, error)

	// Removes a machine image imported with [Provider.ImportMachineImage].
	//
	// After removal, the image cannot be used to create new instances.
	// Instances already created from it are not affected.
	RemoveMachineImage(ctx context.Context, id string) error

	// Creates and starts a new instance from an imported machine image.
	//
	// img is an ID returned by [Provider.ImportMachineImage]. info gives the
	// resource requirements, which the provider maps to its native instance
	// type, the user data the instance reads when it boots, and the ports to
	// make reachable. Where the instance finds its user data depends on the
	// provider; the local provider writes it to [lima.UserDataPath]. The same
	// image can create many instances. Returns the new instance's identifier
	// once it runs, or [ErrInstanceExists] if the provider can hold only one
	// instance and it exists. On failure, no partial state is left behind.
	CreateInstance(ctx context.Context, img string, info InstanceInfo) (string, error)

	// Removes the instance and all its persistent state.
	//
	// A started instance is stopped first. Disks, snapshots, and provider
	// resources are removed, and the instance cannot be recovered. Returns
	// [ErrInstanceNotFound] if the instance does not exist, and an error if
	// removal does not finish before ctx ends.
	RemoveInstance(ctx context.Context, id string) error

	// Starts the instance and blocks until it runs.
	//
	// Returns [ErrInstanceNotFound] if the instance does not exist,
	// [ErrInstanceStarted] if it is already started, and an error if it does
	// not start before ctx ends. On error, the instance is left in the state
	// it was in before.
	StartInstance(ctx context.Context, id string) error

	// Stops the instance and keeps its persistent state.
	//
	// Containers on the instance stop as part of the shutdown. The instance can
	// be started again with StartInstance. Returns [ErrInstanceNotFound] if the
	// instance does not exist, [ErrInstanceNotStarted] if it is already
	// stopped, and an error if it does not stop before ctx ends. On error,
	// cleanup is best effort and the instance may be partly stopped.
	StopInstance(ctx context.Context, id string) error

	// Returns the current state of the instance.
	//
	// Returns [StateNotCreated] if the instance was never created or has been
	// removed, [StateStopped] if it exists but is not started, and
	// [StateStarted] if it runs. Returns an error only if the provider cannot
	// be queried.
	ReadInstanceState(ctx context.Context, id string) (InstanceState, error)

	// Returns the identifiers of all instances the provider knows, in any state.
	ListInstances(ctx context.Context) ([]string, error)

	// Executes a command on the instance, outside any container.
	//
	// stdout and stderr receive output as it is produced. Returns the exit
	// code and a nil error when the process exits, whatever the code. Returns
	// an error only if the command could not start or ctx ended first.
	ExecInstance(ctx context.Context, id string, stdout, stderr io.Writer, command string, args ...string) (int, error)

	// Returns the host where the ports of the instance ([InstanceInfo.Ports])
	// are reachable from this computer.
	//
	// Returns [ErrInstanceNotFound] if the instance does not exist.
	InstanceAddress(ctx context.Context, id string) (string, error)
}
