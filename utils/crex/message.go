package crex

import (
	"fmt"
	"io"
)

// Text that stands for a private value in a report.
const redactedMarker = "<redacted>"

// Text added to an error, kept as its format and arguments.
//
// The arguments stay apart from the format, so that a report can leave out
// the private ones ([Safe]).
type message struct {
	format string // Format, as for fmt.Sprintf.
	args   []any  // Arguments of the format.
}

// Whether the message has no text.
func (m message) empty() bool {
	return m.format == ""
}

// Returns the text of the message.
func (m message) String() string {
	if len(m.args) == 0 {
		return m.format
	}
	return fmt.Sprintf(m.format, m.args...)
}

// Returns the text of the message, with every argument that is not marked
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

// Value marked safe to include in a report.
type safe struct {
	value any // The value.
}

// Marks v as fine to include in a report to the developers.
//
// A report must hold no data about or of the user. Arguments of messages and
// values of details may hold such data, so a report replaces each of them with
// a marker, unless it is marked safe. Mark a value safe only when it can never
// hold user data, such as a count, an error code, or a version of the program.
// Anywhere but in a report, a value shows the same whether it is marked or not.
// [Builder.Public] is a different mark, for another reader: it lets a server
// show the reason of an error to its client.
func Safe(v any) any {
	return safe{value: v}
}

// Writes the value as the verb and flags of f would write it unmarked.
func (s safe) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), s.value)
}

// Value left out of a report.
type private struct{}

// Writes the marker that stands for a private value.
func (private) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, redactedMarker)
}

// Returns v when it is marked [Safe], and a stand-in for it otherwise.
func redact(v any) any {
	if _, ok := v.(safe); ok {
		return v
	}
	return private{}
}
