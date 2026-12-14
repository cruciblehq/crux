package workload

import (
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/mediatype"
)

// Encoding of message bodies in the workload protocol.
const BodyFormat = codec.JSON

// Media types for message bodies encoded in [BodyFormat].
//
// Each follows the pattern application/vnd.crucible.workload.{name}.v0, named
// after the body it describes. A message body carries its type with the suffix
// of [BodyFormat] (see [mediatype.MediaType.With]).
const (
	MediaTypeIdentity mediatype.MediaType = "application/vnd.crucible.workload.identity.v0" // [Identity].
	MediaTypeError    mediatype.MediaType = "application/vnd.crucible.workload.error.v0"    // [Error] returned with a failure status.
)
