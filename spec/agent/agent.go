package agent

import (
	"context"
	"io"

	"github.com/cruciblehq/spec/manifest"
)

// The agent on one instance, which runs the slices of each blueprint on it.
//
// An Agent is reached through one closable handle. It stores images, creates
// build containers from them, and runs the slices it receives, and its
// responsibilities grow with the protocol. Calling any method after
// [Agent.Close] results in undefined behaviour. Containers are created with
// [Agent.Load] and own all operations on their writable snapshot.
type Agent interface {

	// Imports an OCI image archive into the agent's image store.
	//
	// r must be an OCI tar archive as produced by [Agent.Export]. The image
	// can be passed to Load, Export, Extract, Inspect, or Remove. The image is
	// unpacked so all layer snapshots exist.
	Import(ctx context.Context, r io.Reader) (ImageID, error)

	// Imports a package archive for blueprint.
	//
	// r is the package archive of a local resource, as a registry would serve
	// it. The agent keeps it in its archive cache and finds it by the digest of
	// the archive when [Agent.Apply] names that local resource and digest,
	// without reading the local file itself. An agent that does not accept
	// local resources refuses it with an error tagged [ErrLocalResource].
	ImportPackage(ctx context.Context, blueprint manifest.BlueprintID, r io.Reader) error

	// Exports the image as an OCI tar archive written to w.
	//
	// image must be returned by [Agent.Import] or [Container.Commit]. The
	// archive includes all layer blobs, manifests, and config descriptors
	// and can be imported again via [Agent.Import].
	Export(ctx context.Context, image ImageID, w io.Writer) error

	// Extracts a directory tree from the image as a tar stream.
	//
	// image must be returned by [Agent.Import] or [Container.Commit]. path is
	// matched against the merged view of all image layers. The returned
	// [io.ReadCloser] must be closed by the caller.
	Extract(ctx context.Context, image ImageID, path string) (io.ReadCloser, error)

	// Returns the OCI image config of the image.
	//
	// The returned [ImageConfig] holds the execution defaults baked into the
	// image, which are the values in effect before [ExecOptions] overrides
	// them at container start. image must be returned by [Agent.Import] or
	// [Container.Commit].
	Inspect(ctx context.Context, image ImageID) (ImageConfig, error)

	// Removes the image from the store.
	//
	// image must be returned by [Agent.Import] or [Container.Commit]. The
	// caller is responsible for ensuring no containers are using the image
	// before removing it.
	Remove(ctx context.Context, image ImageID) error

	// Creates a new build container from an image.
	//
	// image must be returned by [Agent.Import] or [Container.Commit].
	// Allocates a persistent writable snapshot with the image as parent. The
	// container is not started until [Container.Start] is called and must be
	// released with [Container.Destroy] when no longer needed.
	Load(ctx context.Context, image ImageID, opts ExecOptions) (Container, error)

	// Runs the slices of a version of a blueprint on the instance.
	//
	// The agent gets the images of the services, sets up the slices, and
	// starts the workers of every replica, each from its image with a fresh
	// writable layer. The agent keeps the request, without its token, across
	// restarts of the agent and the instance, and restarts a worker that
	// exits. Applying the same request again does nothing; applying a
	// different one for the same blueprint version fails with an error tagged
	// [ErrBlueprintChanged], since a version of a blueprint never changes. The
	// blueprint runs until [Agent.DestroyBlueprint].
	Apply(ctx context.Context, req ApplyRequest) error

	// Returns the state of blueprint on the instance.
	//
	// Fails with an error tagged [ErrNotFound] when the instance does not run
	// the blueprint.
	InspectBlueprint(ctx context.Context, blueprint manifest.BlueprintID) (BlueprintStatus, error)

	// Returns the blueprints the instance runs, ordered by name and version.
	ListBlueprints(ctx context.Context) ([]manifest.BlueprintID, error)

	// Destroys everything blueprint has on the instance.
	//
	// Stops its workers and removes its slices, its images, and its record.
	// Succeeds when the instance does not run the blueprint.
	DestroyBlueprint(ctx context.Context, blueprint manifest.BlueprintID) error

	// Checks that the agent can serve requests.
	//
	// Returns nil when the agent and the services it depends on are
	// reachable, and an error describing the failure otherwise.
	Health(ctx context.Context) error

	// Closes the handle and releases its underlying connection.
	//
	// Does not affect images or running containers. After Close, the handle
	// must not be used again.
	Close() error
}
