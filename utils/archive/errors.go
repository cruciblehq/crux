package archive

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrInvalidArchive      = crex.New("invalid archive")
	ErrInvalidPath         = crex.New("invalid archive path")
	ErrUnsupportedFileType = crex.New("unsupported file type")
	ErrUnsupportedFormat   = crex.New("unsupported archive format")
	ErrFileNotFound        = crex.New("file not found in archive")
	ErrFileTooLarge        = crex.New("file in archive is too large")
)
