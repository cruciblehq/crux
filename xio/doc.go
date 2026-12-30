// Package xio extends [io] with small readers and writers.
//
// [NewReadCloser] attaches a close function to a reader, [NopWriteCloser] gives
// a writer a Close that does nothing, [NewLineWriter] turns written bytes into
// whole lines, and [TrackingWriter] tracks whether any byte was written.
package xio
