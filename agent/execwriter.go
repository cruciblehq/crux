package agent

import (
	"io"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Largest output chunk one [ExecOutput] message carries.
//
// Output is base64 inside the message, which grows it by a third, so chunks of
// this size stay well under [MaxExecMessageSize].
const MaxExecChunkSize = 8 << 20

// Writes the streamed response to an [ExecRequest].
//
// Each [ExecResponse] is one JSON object followed by a newline. The stream is
// always JSON, whatever [BodyFormat] is, because the framing needs every
// message on a single line.
type ExecWriter struct {
	w io.Writer // Destination stream.
}

// Returns a writer of execution messages to w.
func NewExecWriter(w io.Writer) *ExecWriter {
	return &ExecWriter{w: w}
}

// Writes msg as one line, then flushes w when it can be flushed.
//
// Fails with [ErrInvalidExecMessage] when the encoded message
// exceeds [MaxExecMessageSize]. Nothing is written then.
func (e *ExecWriter) Send(msg ExecResponse) error {
	data, err := codec.Encode(msg, codec.JSON)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > MaxExecMessageSize {
		return crex.Newf(ErrInvalidExecMessage, "encoding has %d bytes, more than the limit of %d", len(data), MaxExecMessageSize)
	}
	if _, err := e.w.Write(data); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the execution message could not be written").
			Err()
	}
	if f, ok := e.w.(interface{ Flush() }); ok {
		f.Flush()
	}
	return nil
}

// Sends p as [ExecOutput] messages on stream s.
//
// p is split into chunks of at most [MaxExecChunkSize] bytes, one message
// each.
func (e *ExecWriter) Output(s Stream, p []byte) error {
	for len(p) > 0 {
		n := min(len(p), MaxExecChunkSize)
		if err := e.Send(ExecResponse{
			Type:   ExecOutput,
			Stream: s,
			Data:   p[:n],
		}); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

// Returns a writer that sends each write as output on stream s.
//
// Large writes are split as in [ExecWriter.Output].
func (e *ExecWriter) Stream(s Stream) io.Writer {
	return &streamWriter{
		out:    e,
		stream: s,
	}
}
