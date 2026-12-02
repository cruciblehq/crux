package iox

import "io"

// Writer that records whether any byte reached the writer it wraps.
//
// Useful when a failure must be handled differently once output has started,
// such as an HTTP response whose status is already sent.
type TrackingWriter struct {
	w       io.Writer // Writer the bytes go to.
	written bool      // Whether a write passed at least one byte to w.
}

// Returns a writer that passes writes to w and records whether any byte
// reached it.
func NewTrackingWriter(w io.Writer) *TrackingWriter {
	return &TrackingWriter{w: w}
}

// Writes p to the wrapped writer.
func (t *TrackingWriter) Write(p []byte) (int, error) {
	n, err := t.w.Write(p)
	if n > 0 {
		t.written = true
	}
	return n, err
}

// Whether any byte reached the wrapped writer.
func (t *TrackingWriter) Written() bool {
	return t.written
}
