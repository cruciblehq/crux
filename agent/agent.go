package agent

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/manifest/bundle"
)

// The interface for an agent on one instance.
//
// Methods of this interface take the identity of what they act uppon. IDs for
// leases, images, and containers are assigned by the agent; IDs for blueprints
// are assigned by the client. A method that acts on an entity that the instance
// doesn't know fails with an error. Requests are not idempotent. After calling
// [Agent.Close], all calls fail with an error. Every image and container a
// client makes belongs to a lease.
type Agent interface {

	// Creates a lease that lasts until [Agent.RemoveLease] removes it or ctx
	// ends.
	//
	// The lease holds images and containers. When ctx ends, the lease is
	// removed as [Agent.RemoveLease] would, once no request uses it.
	CreateLease(ctx context.Context) (LeaseID, error)

	// Removes the lease.
	//
	// Running containers are stopped first. An image that another lease also
	// holds stays until that lease is removed too.
	RemoveLease(ctx context.Context, id LeaseID) error

	// Imports an image into the agent's image store, held by the given lease.
	//
	// r must be an OCI tar archive, as [Agent.ExportImage] writes. When the
	// archive holds several images, only the first is kept. The image is
	// unpacked so all layer snapshots exist. Importing an image that has
	// already been imported adds the lease to the leases that hold it.
	ImportImage(ctx context.Context, lease LeaseID, r io.Reader) (ImageID, error)

	// Writes the image as an OCI tar archive to w.
	//
	// The archive holds all layer blobs, manifests, and configuration
	// descriptors, and can be imported again with [Agent.ImportImage].
	// Fails with an error when the store has no such image.
	ExportImage(ctx context.Context, image ImageID, w io.Writer) error

	// Returns the directory at path in the image as a tar stream.
	//
	// path is matched against the merged view of all image layers. Fails with
	// [ErrImageNotFound] when the image doesn't exist, and [ErrPathNotFound]
	// when path doesn't exist in any layer. The caller must close the returned
	// [io.ReadCloser].
	ExportImageFiles(ctx context.Context, image ImageID, path string) (io.ReadCloser, error)

	// Returns the image's configuration.
	//
	// The configuration holds the execution defaults baked into the image,
	// which are in effect before [ExecOptions] override them. Fails with an
	// error tagged [ErrImageNotFound] when the store has no such image.
	ReadImageConfig(ctx context.Context, image ImageID) (ImageConfig, error)

	// Creates a container from the image, held by the lease.
	//
	// The container gets a persistent writable snapshot with the image as its
	// parent. profile relaxes its baseline, and opts apply to its main process.
	// The container is not running. Fails with [ErrInvalidContainerInfo] when
	// image, profile, or opts is not valid ([ContainerInfo.Validate]), such as
	// a profile the agent does not define.
	CreateContainer(ctx context.Context, lease LeaseID, image ImageID, profile Profile, opts ExecOptions) (ContainerID, error)

	// Starts the container's main process.
	//
	// The command comes from the Entrypoint and Cmd of the image the container
	// was created from. Fails with [ErrContainerRunning] when the container is
	// already running.
	StartContainer(ctx context.Context, id ContainerID) error

	// Stops the container's main process.
	//
	// Sends a graceful termination signal and kills the process after a grace
	// period. The writable snapshot is kept. Fails with [ErrContainerNotRunning]
	// when the container is not running.
	StopContainer(ctx context.Context, id ContainerID) error

	// Executes a command in the container and returns the exit code.
	//
	// The command is passed as a single argument to opts.Shell, or to the
	// default shell. Changes to the files accumulate in the writable snapshot.
	// Output is written to stdout and stderr. A nonzero exit code is a normal
	// result. The error is for a command that could not be executed or waited
	// on. It is tagged [ErrInvalidExecRequest] when command or opts is not
	// valid ([ExecRequest.Validate]), and [ErrContainerNotRunning] when the
	// container is not running.
	ExecContainer(ctx context.Context, id ContainerID, stdout, stderr io.Writer, command string, opts ExecOptions) (int, error)

	// Applies an uncompressed tar archive to the container's writable snapshot.
	//
	// Entries are applied as absolute paths in the container, keeping ownership,
	// permissions, and timestamps. OCI whiteout entries follow the rules of
	// image layers. The main process is not affected. Entries must belong to
	// user and group IDs from 0 to 65534, which every container maps.
	ImportContainerFiles(ctx context.Context, id ContainerID, r io.Reader) error

	// Returns the configuration of the image [Agent.CommitContainer] will create.
	//
	// That is the configuration set with [Agent.UpdateContainerImageConfig], or
	// the configuration of the image the container was created from.
	ReadContainerImageConfig(ctx context.Context, id ContainerID) (ImageConfig, error)

	// Sets the configuration of the image [Agent.CommitContainer] will create.
	//
	// Creates no image and does not affect the writable snapshot.
	UpdateContainerImageConfig(ctx context.Context, id ContainerID, cfg ImageConfig) error

	// Creates an image from the container's current state.
	//
	// The image holds the changes in the writable snapshot and the configuration
	// of [Agent.ReadContainerImageConfig], with a history entry with createdBy,
	// which says how the image was made. The container's lease holds the image.
	// The container is not affected. Fails with [ErrUnsupportedFile] when a
	// changed file has something an image cannot store, such as an ACL.
	CommitContainer(ctx context.Context, id ContainerID, createdBy string) (ImageID, error)

	// Removes the container and its writable snapshot.
	//
	// Fails with [ErrContainerRunning] when the container is running.
	RemoveContainer(ctx context.Context, id ContainerID) error

	// Creates the blueprint id on the instance from info, without starting it.
	//
	// The agent gets every service's image: pulls a service in a registry, and
	// finds a local resource imported with [Agent.ImportBundle]. It keeps the
	// blueprint, without its token, across restarts of the agent and instance.
	// Fails with [ErrBlueprintExists] when the instance has the blueprint,
	// since a blueprint never changes, and [ErrInvalidDigest] when an archive
	// does not have the digest its reference names.
	CreateBlueprint(ctx context.Context, id bundle.BlueprintID, info BlueprintInfo) error

	// Starts the blueprint.
	//
	// Sets up its slices and starts every replica's workers, each from its
	// image with a new writable layer. A worker that exits is started again.
	// The blueprint keeps running across restarts of the agent and the instance.
	// Fails with [ErrBlueprintRunning] when the blueprint is running.
	StartBlueprint(ctx context.Context, id bundle.BlueprintID) error

	// Stops the blueprint's workers.
	//
	// Keeps its images and its record. Fails with [ErrBlueprintNotRunning]
	// when the blueprint is not running.
	StopBlueprint(ctx context.Context, id bundle.BlueprintID) error

	// Returns the blueprint's state.
	ReadBlueprint(ctx context.Context, id bundle.BlueprintID) (Blueprint, error)

	// Returns the blueprints on the instance, ordered by name and version.
	ListBlueprints(ctx context.Context) ([]bundle.BlueprintID, error)

	// Removes the slices, images, and record of the blueprint.
	//
	// Fails with [ErrBlueprintRunning] when the blueprint is running.
	RemoveBlueprint(ctx context.Context, id bundle.BlueprintID) error

	// Imports a bundle.
	//
	// r is a local resource's bundle. The agent keeps it and finds it by its
	// digest when a blueprint names that local resource and digest, without
	// reading the local file itself. Returns the digest the agent keeps the
	// bundle under. An agent that does not accept local resources refuses it
	// with [ErrUnsupportedLocalResource].
	ImportBundle(ctx context.Context, r io.Reader) (string, error)

	// Checks that the agent can serve requests.
	//
	// Returns nil when the agent and the services it depends on are reachable,
	// and an error describing the failure otherwise.
	Health(ctx context.Context) error

	// Closes the agent and releases its connection.
	//
	// Does not affect images, containers, or blueprints. After Close, every
	// other method fails with [ErrClosed], and closing again
	// does nothing and returns nil.
	Close() error
}
