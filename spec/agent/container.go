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
	ID ContainerID `codec:"id"` // Identity of the container.
}

// Describes a container to create.
type ContainerInfo struct {
	Image   ImageID     `codec:"image"`   // Image the container is created from.
	Options ExecOptions `codec:"options"` // Options of the main process.
}

// Requests an image from the current state of a container.
type CommitRequest struct {
	CreatedBy string `codec:"created_by"` // How the image was made, recorded as created_by in its history.
}
