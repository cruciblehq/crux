package agent

import (
	"bufio"
	"errors"
	"io"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// Reads the streamed response to an [ExecRequest].
type ExecReader struct {
	s *bufio.Scanner // Line scanner over the source stream.
}

// Returns a reader of execution messages from r.
func NewExecReader(r io.Reader) *ExecReader {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), MaxExecMessageSize)
	return &ExecReader{s: s}
}

// Returns the next message.
//
// Empty lines are skipped. Returns [io.EOF] when the stream ends cleanly, and
// fails with [ErrInvalidExecMessage] when a line cannot be decoded, is not a
// valid message ([ExecResponse.Validate]), or exceeds [MaxExecMessageSize].
func (e *ExecReader) Next() (ExecResponse, error) {
	var msg ExecResponse
	for e.s.Scan() {
		if len(e.s.Bytes()) == 0 {
			continue
		}
		if err := codec.Decode(e.s.Bytes(), &msg, codec.JSON); err != nil {
			return msg, crex.Wrap(ErrInvalidExecMessage, err)
		}
		if err := msg.Validate(); err != nil {
			return msg, err
		}
		return msg, nil
	}
	err := e.s.Err()
	if errors.Is(err, bufio.ErrTooLong) {
		return msg, crex.Newf(ErrInvalidExecMessage, "line is longer than %d bytes", MaxExecMessageSize)
	}
	if err != nil {
		return msg, crex.From(crex.Explain(err)).
			Reason("the stream of execution messages could not be read").
			Err()
	}
	return msg, io.EOF
}
