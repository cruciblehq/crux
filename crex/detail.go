package crex

import "fmt"

// Fact about a failure, as a key and a value.
type detail struct {
	key   string // What the value is.
	value any    // The value, which may be marked [Safe].
}

// Returns the value as text.
func (d detail) text() string {
	return fmt.Sprint(d.value)
}

// Returns the value as text for a report, which is a marker unless the value
// is marked [Safe].
func (d detail) redacted() string {
	return fmt.Sprint(redact(d.value))
}
