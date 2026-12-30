package crex

import (
	"fmt"
)

// Text that stands for a private value in a report.
const redactedMarker = "<redacted>"

// Text added to an error, kept as its format and arguments.
//
// The arguments stay apart from the format, so that a report can leave out
// the private ones ([Safe]).
type message struct {
	format string // Format, as for fmt.Sprintf.
	args   []any  // The format's arguments.
}

// Whether the message has no text.
func (m message) empty() bool {
	return m.format == ""
}

// Returns the message's text.
func (m message) String() string {
	if len(m.args) == 0 {
		return m.format
	}
	return fmt.Sprintf(m.format, m.args...)
}

// Returns the message's text, with every argument that is not marked
// [Safe] replaced by a marker.
func (m message) redacted() string {
	if len(m.args) == 0 {
		return m.format
	}
	args := make([]any, len(m.args))
	for i, arg := range m.args {
		args[i] = redact(arg)
	}
	return fmt.Sprintf(m.format, args...)
}
