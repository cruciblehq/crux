package agent

import ocispec "github.com/opencontainers/image-spec/specs-go/v1"

// OCI image configuration.
//
// Alias of the OCI image-spec config type. This carries the execution defaults
// for an image (entrypoint, cmd, env, working directory, user, exposed ports,
// and so on).
type ImageConfig = ocispec.ImageConfig

// Identifies an image in the agent's store.
//
// The agent names each image by the digest of its manifest, such as
// "sha256:...", so the identity is a single path segment.
type ImageID string

// An image in the agent's store.
//
// Returned when the agent imports an image or commits a container.
type Image struct {
	ID ImageID `codec:"id"` // Identity of the image.
}
