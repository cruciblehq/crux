package xio

import "io"

// A writer whose Close does nothing.
type nopWriteCloser struct {
	io.Writer
}

// Returns w as an [io.WriteCloser] whose Close does nothing and returns nil.
//
// It is the writer's counterpart of [io.NopCloser], for a caller that must
// return a writer to close, where closing must not close w.
func NopWriteCloser(w io.Writer) io.WriteCloser {
	return nopWriteCloser{w}
}

// Does nothing and returns nil.
func (nopWriteCloser) Close() error {
	return nil
}
