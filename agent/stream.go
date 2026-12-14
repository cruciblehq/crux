package agent

// Name of a stream of process output.
//
// The output of a command is multiplexed over one or more named streams (not
// just stdout and stderr). Names enclosed in angle brackets (e.g.,
// [StreamStdout] and [StreamStderr]) are reserved by the protocol. Any other
// name denotes a custom stream.
type Stream string

// Reserved protocol streams.
const (
	StreamStdout Stream = "<stdout>" // Standard output.
	StreamStderr Stream = "<stderr>" // Standard error.
)

// Whether the stream name is reserved.
//
// Reserved names are enclosed in angle brackets. The protocol owns that
// namespace, so streams defined by an application must use something else.
func (s Stream) Reserved() bool {
	return len(s) >= 3 && s[0] == '<' && s[len(s)-1] == '>'
}
