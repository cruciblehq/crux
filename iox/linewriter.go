package iox

import (
	"bytes"
	"io"
	"sync"
)

// Writer that passes each complete line it receives to a function.
type lineWriter struct {
	mu   sync.Mutex        // Guards buf.
	buf  []byte            // Bytes received after the last complete line.
	emit func(line string) // Receives each line, without its newline.
}

// Returns a writer that calls emit with each complete line written to it.
//
// Lines end with '\n', which emit does not receive. Bytes after the last
// newline wait for the next write. Safe for concurrent use; emit is never
// called concurrently.
func NewLineWriter(emit func(line string)) io.Writer {
	return &lineWriter{emit: emit}
}

// Appends p to the pending bytes and emits every complete line.
func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}
