package agent

// Identifies a container.
//
// The agent names each container when it creates it, and the client names it
// on every later operation on that container. The identity is opaque to the
// client.
type ContainerID string

// A container on the instance.
//
// Returned when the agent creates a container.
type Container struct {
	ID ContainerID `codec:"id"` // The container's identity.
}

// Describes a container to create.
type ContainerInfo struct {
	Image   ImageID     `codec:"image"`             // Image the container is created from.
	Profile Profile     `codec:"profile,omitempty"` // What the container's baseline is relaxed for; none when empty.
	Options ExecOptions `codec:"options"`           // The main process's options.
}

// Requests an image from a container's current state.
type CommitRequest struct {
	CreatedBy string `codec:"created_by"` // How the image was made, written as created_by in its history.
}
