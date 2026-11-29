package agent

// Requests the configuration of an image.
type InspectImageRequest struct {
	Image ImageID `codec:"image"` // Target image.
}

// Carries the configuration of an image.
type InspectImageResponse struct {
	Config ImageConfig `codec:"config"` // The image's configuration.
}
