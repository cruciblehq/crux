package iox

import (
	"io"
	"sync"
)

// Reader whose Close runs a function once.
type readCloser struct {
	io.Reader              // Source of the data.
	close     func() error // Runs on the first Close.
	once      sync.Once    // Makes close run once.
	err       error        // Result of close.
}

// Returns a reader of r whose Close calls c.
//
// c runs on the first Close only, and later calls return its result again,
// so it is safe to release a lock or close several resources in it.
func NewReadCloser(r io.Reader, c func() error) io.ReadCloser {
	return &readCloser{
		Reader: r,
		close:  c,
	}
}

// Runs the close function on the first call and returns its result.
func (r *readCloser) Close() error {
	r.once.Do(func() {
		r.err = r.close()
	})
	return r.err
}
