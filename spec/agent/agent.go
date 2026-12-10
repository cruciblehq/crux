package agent

import (
	"context"
	"io"

	"github.com/cruciblehq/crux/spec/manifest"
)

// The agent on one instance.
//
// An Agent is flat: every method takes the identity of what it acts on. The
// agent names leases, images, and containers, and the client names blueprints.
// A method that acts on a lease, image, container, or blueprint the instance
// does not have fails with an error tagged [ErrLeaseNotFound], [ErrImageNotFound],
// [ErrContainerNotFound], or [ErrBlueprintNotFound]. Creating something that
// exists fails, starting something started fails, and stopping something not
// started fails. After [Agent.Close], every method fails with an error wrapping
// [ErrClosed]. Every image and container a client makes belongs to a lease, and
// leaves the instance with it.
type Agent interface {

	// Creates a lease.
	//
	// The lease holds the images and containers created into it until
	// [Agent.RemoveLease] removes it, or until it goes unused for
	// [LeaseIdleTimeout].
	CreateLease(ctx context.Context) (LeaseID, error)

	// Removes the lease with its containers and images.
	//
	// Started containers are stopped first. An image that another lease also
	// holds stays until that lease is removed too.
	RemoveLease(ctx context.Context, id LeaseID) error

	// Imports an OCI image archive into the agent's image store, held by the
	// lease.
	//
	// r must be an OCI tar archive, as [Agent.ExportImage] writes. When the
	// archive holds several images, only the first is kept. The image is
	// unpacked so all layer snapshots exist. Importing an image the store has
	// adds the lease to the leases that hold it.
	ImportImage(ctx context.Context, lease LeaseID, r io.Reader) (ImageID, error)

	// Writes the image as an OCI tar archive to w.
	//
	// The archive holds all layer blobs, manifests, and config descriptors,
	// and can be imported again with [Agent.ImportImage]. Fails with an error
	// tagged [ErrImageNotFound] when the store has no such image.
	ExportImage(ctx context.Context, image ImageID, w io.Writer) error

	// Returns the directory at path in the image as a tar stream.
	//
	// path is matched against the merged view of all image layers. Fails with
	// an error tagged [ErrImageNotFound] when the store has no such image, and
	// [ErrPathNotFound] when no layer holds path. The caller must close the
	// returned [io.ReadCloser].
	ExportImageFiles(ctx context.Context, image ImageID, path string) (io.ReadCloser, error)

	// Returns the config of the image.
	//
	// The config holds the execution defaults baked into the image, which are
	// in effect before [ExecOptions] override them. Fails with an error tagged
	// [ErrImageNotFound] when the store has no such image.
	ReadImageConfig(ctx context.Context, image ImageID) (ImageConfig, error)

	// Creates a container from the image, held by the lease.
	//
	// The container gets a persistent writable snapshot with the image as its
	// parent. opts apply to its main process. The container is not started.
	CreateContainer(ctx context.Context, lease LeaseID, image ImageID, opts ExecOptions) (ContainerID, error)

	// Starts the main process of the container.
	//
	// The command comes from the Entrypoint and Cmd of the image the container
	// was created from. Fails with an error tagged [ErrContainerStarted] when
	// the container is started.
	StartContainer(ctx context.Context, id ContainerID) error

	// Stops the main process of the container.
	//
	// Sends a graceful termination signal and kills the process after a grace
	// period. The writable snapshot is kept. Fails with an error tagged
	// [ErrContainerNotStarted] when the container is not started.
	StopContainer(ctx context.Context, id ContainerID) error

	// Executes a command in the started container and returns its exit code.
	//
	// The command is passed as a single argument to opts.Shell, or to the
	// default shell. Changes to the files accumulate in the writable snapshot.
	// Output is written to stdout and stderr. A nonzero exit code is a normal
	// result. The error is for a command that could not be executed or waited
	// on, and is tagged [ErrContainerNotStarted] when the container is not
	// started.
	ExecContainer(ctx context.Context, id ContainerID, stdout, stderr io.Writer, command string, opts ExecOptions) (int, error)

	// Applies an uncompressed tar archive to the writable snapshot of the
	// container.
	//
	// Entries are applied as absolute paths in the container, keeping
	// permissions, ownership, and timestamps. OCI whiteout entries follow the
	// rules of image layers. The main process is not affected.
	ImportContainerFiles(ctx context.Context, id ContainerID, r io.Reader) error

	// Returns the config of the image [Agent.CommitContainer] will create.
	//
	// That is the config set with [Agent.UpdateContainerImageConfig], or the
	// config of the image the container was created from.
	ReadContainerImageConfig(ctx context.Context, id ContainerID) (ImageConfig, error)

	// Sets the config of the image [Agent.CommitContainer] will create.
	//
	// Creates no image and does not affect the writable snapshot.
	UpdateContainerImageConfig(ctx context.Context, id ContainerID, cfg ImageConfig) error

	// Creates an image from the current state of the container.
	//
	// The image holds the changes in the writable snapshot and the config of
	// [Agent.ReadContainerImageConfig], with a history entry that holds
	// createdBy, which says how the image was made. The lease of the container
	// holds the image. The container is not affected.
	CommitContainer(ctx context.Context, id ContainerID, createdBy string) (ImageID, error)

	// Removes the container and its writable snapshot.
	//
	// Fails with an error tagged [ErrContainerStarted] when the container is
	// started.
	RemoveContainer(ctx context.Context, id ContainerID) error

	// Creates the blueprint id on the instance from info, without starting it.
	//
	// The agent gets the image of every service: it pulls a service in a
	// registry itself, and finds a local resource among the archives imported
	// with [Agent.ImportPackage]. It keeps the blueprint, without its token,
	// across restarts of the agent and the instance. Fails with an error
	// tagged [ErrBlueprintExists] when the instance has the blueprint, since a
	// blueprint never changes, and [ErrInvalidDigest] when an archive does not
	// have the digest its reference names.
	CreateBlueprint(ctx context.Context, id manifest.BlueprintID, info BlueprintInfo) error

	// Starts the blueprint.
	//
	// Sets up its slices and starts the workers of every replica, each from
	// its image with a fresh writable layer. A worker that exits is started
	// again. The blueprint stays started across restarts of the agent and the
	// instance. Fails with an error tagged [ErrBlueprintStarted] when the
	// blueprint is started.
	StartBlueprint(ctx context.Context, id manifest.BlueprintID) error

	// Stops the workers of the blueprint.
	//
	// Keeps its images and its record. Fails with an error tagged
	// [ErrBlueprintNotStarted] when the blueprint is not started.
	StopBlueprint(ctx context.Context, id manifest.BlueprintID) error

	// Returns the state of the blueprint.
	ReadBlueprint(ctx context.Context, id manifest.BlueprintID) (Blueprint, error)

	// Returns the blueprints on the instance, ordered by name and version.
	ListBlueprints(ctx context.Context) ([]manifest.BlueprintID, error)

	// Removes the slices, images, and record of the blueprint.
	//
	// Fails with an error tagged [ErrBlueprintStarted] when the blueprint is
	// started.
	RemoveBlueprint(ctx context.Context, id manifest.BlueprintID) error

	// Imports a package archive.
	//
	// r is the package archive of a local resource, as a registry would serve
	// it. The agent keeps it and finds it by its digest when a blueprint names
	// that local resource and digest, without reading the local file itself.
	// Returns the digest the agent keeps the archive under, such as "sha256:...".
	// An agent that does not accept local resources refuses it with an error
	// tagged [ErrUnsupportedLocalResource].
	ImportPackage(ctx context.Context, r io.Reader) (string, error)

	// Checks that the agent can serve requests.
	//
	// Returns nil when the agent and the services it depends on are reachable,
	// and an error describing the failure otherwise.
	Health(ctx context.Context) error

	// Closes the agent and releases its connection.
	//
	// Does not affect images, containers, or blueprints. After Close, every
	// other method fails with an error wrapping [ErrClosed], and closing again
	// does nothing and returns nil.
	Close() error
}
