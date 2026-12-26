package agent

import (
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/crex"
)

// OCI image configuration.
//
// Alias of the configuration type of the OCI image specification. This carries
// the execution defaults for an image (entrypoint, cmd, environment variables,
// working directory, user, exposed ports, and so on).
type ImageConfig = ocispec.ImageConfig

// Identifies an image in the agent's store.
//
// The agent names each image by its manifest's digest so the identity is a
// single path segment.
type ImageID string

// An image in the agent's store.
//
// Returned when the agent imports an image or commits a container.
type Image struct {
	ID ImageID `codec:"id"` // The image's identity.
}

// Checks the image.
//
// Fails with [ErrInvalidImage] when ID is empty.
func (i Image) Validate() error {
	if i.ID == "" {
		return crex.Newf(ErrInvalidImage, "the image has no ID")
	}
	return nil
}
