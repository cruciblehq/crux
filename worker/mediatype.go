package worker

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xmime"
)

// Encoding of message bodies in the worker protocol.
const BodyFormat = codec.JSON

// Media types for message bodies encoded in [BodyFormat].
//
// Each follows the pattern application/vnd.crucible.worker.{name}.v0, named
// after the body it describes. A message body carries its type with the suffix
// of [BodyFormat] (see [xmime.MediaType.With]).
const (
	MediaTypeIdentity  xmime.MediaType = "application/vnd.crucible.worker.identity.v0"  // [Identity].
	MediaTypeReadiness xmime.MediaType = "application/vnd.crucible.worker.readiness.v0" // [Readiness].
	MediaTypeError     xmime.MediaType = "application/vnd.crucible.worker.error.v0"     // [Error] returned with a failure status.
)
