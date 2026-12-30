package companion

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xmime"
)

// Encoding of message bodies in the companion protocol.
const BodyFormat = codec.JSON

// Media types for message bodies encoded in [BodyFormat].
//
// Each follows the pattern application/vnd.crucible.companion.{name}.v0, named
// after the body it describes. A message body carries its type with the suffix
// of [BodyFormat] (see [xmime.MediaType.With]).
const (
	MediaTypeIdentity  xmime.MediaType = "application/vnd.crucible.companion.identity.v0"  // [WorkerIdentity].
	MediaTypeReadiness xmime.MediaType = "application/vnd.crucible.companion.readiness.v0" // [WorkerReadiness].
	MediaTypeError     xmime.MediaType = "application/vnd.crucible.companion.error.v0"     // [Error] returned with a failure status.
)
