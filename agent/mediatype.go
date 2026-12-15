package agent

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xmime"
)

// Encoding of message bodies in the agent protocol.
const BodyFormat = codec.JSON

// Media types for message bodies encoded in [BodyFormat].
//
// Each follows the pattern application/vnd.crucible.agent.{name}.v0, named
// after the body it describes. A message body carries its type with the
// suffix of [BodyFormat] (see [xmime.MediaType.With]).
const (
	MediaTypeHandshakeRequest  xmime.MediaType = "application/vnd.crucible.agent.handshake-request.v0"  // [HandshakeRequest].
	MediaTypeHandshakeResponse xmime.MediaType = "application/vnd.crucible.agent.handshake-response.v0" // [HandshakeResponse].
	MediaTypeEnrollResponse    xmime.MediaType = "application/vnd.crucible.agent.enroll-response.v0"    // [EnrollResponse].
	MediaTypeCertifyRequest    xmime.MediaType = "application/vnd.crucible.agent.certify-request.v0"    // [CertifyRequest].
	MediaTypeLease             xmime.MediaType = "application/vnd.crucible.agent.lease.v0"              // [Lease].
	MediaTypeImage             xmime.MediaType = "application/vnd.crucible.agent.image.v0"              // [Image].
	MediaTypeImageConfig       xmime.MediaType = "application/vnd.crucible.agent.image-config.v0"       // [ImageConfig].
	MediaTypeContainer         xmime.MediaType = "application/vnd.crucible.agent.container.v0"          // [Container].
	MediaTypeContainerInfo     xmime.MediaType = "application/vnd.crucible.agent.container-info.v0"     // [ContainerInfo].
	MediaTypeExecRequest       xmime.MediaType = "application/vnd.crucible.agent.exec-request.v0"       // [ExecRequest].
	MediaTypeCommitRequest     xmime.MediaType = "application/vnd.crucible.agent.commit-request.v0"     // [CommitRequest].
	MediaTypeBlueprint         xmime.MediaType = "application/vnd.crucible.agent.blueprint.v0"          // [Blueprint].
	MediaTypeBlueprintInfo     xmime.MediaType = "application/vnd.crucible.agent.blueprint-info.v0"     // [BlueprintInfo].
	MediaTypeBlueprintList     xmime.MediaType = "application/vnd.crucible.agent.blueprint-list.v0"     // [BlueprintList].
	MediaTypeError             xmime.MediaType = "application/vnd.crucible.agent.error.v0"              // [Error] returned with a failure status.
)

// Media types for data bodies and the exec stream, used as is.
const (
	MediaTypeImageArchive   xmime.MediaType = "application/vnd.crucible.agent.image-archive.v0"   // OCI image tar archive.
	MediaTypePackageArchive xmime.MediaType = "application/vnd.crucible.agent.package-archive.v0" // Package archive of a resource, tar.zst.
	MediaTypeFileTree       xmime.MediaType = "application/vnd.crucible.agent.file-tree.v0"       // Uncompressed tar of files in an image or a container.
	MediaTypeExecResponse   xmime.MediaType = "application/vnd.crucible.agent.exec-response.v0"   // Stream of [ExecResponse] messages, one JSON object per line.
)
