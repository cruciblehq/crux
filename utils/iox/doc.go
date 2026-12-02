// Package iox provides small [io] readers and writers.
//
// [NewReadCloser] attaches a close function to a reader, [NewLineWriter] turns
// written bytes into whole lines, and [TrackingWriter] records whether any byte
// was written.
package iox
