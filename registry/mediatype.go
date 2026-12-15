package registry

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/xmime"
)

// Encoding of message bodies in the registry API.
//
// Bodies carry their media type with this format's suffix (see
// [xmime.MediaType.With]), except [MediaTypeArchive], which is binary.
const BodyFormat = codec.JSON

// Media types of the Crucible registry API.
//
// Each follows the pattern application/vnd.crucible.registry.{name}.v0. They
// are used in Content-Type headers for request bodies and Accept headers for
// response format negotiation. Info types are the bodies of PUT requests that
// create an entity, except [MediaTypeReleaseInfo], which is the message part
// of a multipart body. Update types are the bodies of PATCH requests.
const (
	MediaTypeError           xmime.MediaType = "application/vnd.crucible.registry.error.v0"            // Error responses with codes and messages.
	MediaTypeNamespaceInfo   xmime.MediaType = "application/vnd.crucible.registry.namespace-info.v0"   // Body that creates a namespace.
	MediaTypeNamespaceUpdate xmime.MediaType = "application/vnd.crucible.registry.namespace-update.v0" // Body that changes a namespace.
	MediaTypeNamespace       xmime.MediaType = "application/vnd.crucible.registry.namespace.v0"        // Namespace with its resource count.
	MediaTypeNamespaceList   xmime.MediaType = "application/vnd.crucible.registry.namespace-list.v0"   // One page of namespaces.
	MediaTypeResourceInfo    xmime.MediaType = "application/vnd.crucible.registry.resource-info.v0"    // Body that creates a resource.
	MediaTypeResourceUpdate  xmime.MediaType = "application/vnd.crucible.registry.resource-update.v0"  // Body that changes a resource.
	MediaTypeResource        xmime.MediaType = "application/vnd.crucible.registry.resource.v0"         // Resource with its release count and latest version.
	MediaTypeResourceList    xmime.MediaType = "application/vnd.crucible.registry.resource-list.v0"    // One page of resources.
	MediaTypeReleaseInfo     xmime.MediaType = "application/vnd.crucible.registry.release-info.v0"     // [ReleaseInfo], the message part of a release create request.
	MediaTypeRelease         xmime.MediaType = "application/vnd.crucible.registry.release.v0"          // Release with archive details.
	MediaTypeReleaseList     xmime.MediaType = "application/vnd.crucible.registry.release-list.v0"     // One page of releases.
	MediaTypeArchive         xmime.MediaType = "application/vnd.crucible.registry.archive.v0"          // Archive (tar.zst), the data part of a release create request, and what a download returns.
)
