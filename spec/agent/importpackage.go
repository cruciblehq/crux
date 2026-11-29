package agent

import "github.com/cruciblehq/spec/manifest"

// Requests the import of a package archive into the store of a blueprint.
//
// The message is the first part of a multipart body, and the archive
// ([MediaTypePackageArchive]) is the second.
type ImportPackageRequest struct {
	Blueprint manifest.BlueprintID `codec:"blueprint"` // Blueprint whose store receives the archive.
}

// Confirms that the package archive was imported.
type ImportPackageResponse struct {
}
