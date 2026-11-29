package agent

// Requests the import of an OCI archive into the agent's image store.
//
// The message is the first part of a multipart body, and the archive
// ([MediaTypeImageArchive]) is the second.
type ImportRequest struct {
}

// Carries the identifier of a newly imported image.
type ImportResponse struct {
	Image ImageID `codec:"image"` // Imported image.
}
