package client

import (
	"fmt"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest"
)

// The subjects a request names: a lease, an image, a path in an image, a
// container, or a blueprint.
//
// Fields the request does not name are empty.
type subject struct {
	lease     agent.LeaseID        // Lease the request acts in.
	image     agent.ImageID        // Image the request acts on.
	path      string               // Path in the image the request reads.
	container agent.ContainerID    // Container the request acts on.
	blueprint manifest.BlueprintID // Blueprint the request acts on.
}

// Returns the request's lease, or "" when it names none.
func (s subject) leaseName() string {
	return string(s.lease)
}

// Returns the request's image, or "" when it names none.
func (s subject) imageName() string {
	return string(s.image)
}

// Returns the request's path, or "" when it names none.
func (s subject) pathName() string {
	return s.path
}

// Returns the request's container, or "" when it names none.
func (s subject) containerName() string {
	return string(s.container)
}

// Returns the request's blueprint as name and version, such as
// "acme/shop 1.0.0", or "" when it names none.
func (s subject) blueprintName() string {
	if s.blueprint.Name == "" {
		return ""
	}
	return fmt.Sprintf("%s %s", s.blueprint.Name, s.blueprint.Version)
}
