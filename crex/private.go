package crex

import (
	"fmt"
	"io"
)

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
