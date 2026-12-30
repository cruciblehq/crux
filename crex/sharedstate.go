package crex

import (
	"io"
	"log/slog"
	"sync"
)

// Holds the mutable state shared between a parent handler and its children
// (created via WithAttrs/WithGroup).
type sharedState struct {
	mux       sync.RWMutex    // Guards buffer, formatter, and stream.
	level     slog.Leveler    // Minimum level for records to be processed.
	buffer    []RecordContext // Buffered records pending a formatter.
	formatter Formatter       // Formatter used to write records; nil means buffer-only.
	stream    io.Writer       // Destination stream; defaults to os.Stderr.
}
