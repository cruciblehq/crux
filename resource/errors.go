package resource

import "github.com/cruciblehq/crux/crex"

var (
	ErrUnsupportedType     = crex.New("unsupported resource type")
	ErrBuildOutputNotFound = crex.New("build output not found")
	ErrFileSystemOperation = crex.New("file system operation failed")
)
