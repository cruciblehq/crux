package agent

// Requests removal of an image.
type RemoveRequest struct {
	Image ImageID `codec:"image"` // Target image.
}

// Confirms the removal of an image.
type RemoveResponse struct {
}
