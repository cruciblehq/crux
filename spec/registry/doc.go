// Package registry defines the data types, interface, and validation rules for
// the Crucible artifact registry.
//
// The registry organizes versioned artifacts into a three-level hierarchy:
// namespaces contain resources, resources contain versions. Versions are
// private when pushed and can still change; a version made public is final.
// Each version can hold a compressed archive artifact.
//
// Each entity in the hierarchy is represented by four types. Info types carry
// mutable fields for create and update requests. Summary types provide
// lightweight metadata for list responses. Full types include the complete
// entity with nested summaries of children. List types wrap a slice of
// summaries with a count. For example, [NamespaceInfo] carries the fields for
// creating or updating a namespace, [NamespaceSummary] is the compact form
// returned inside lists, [Namespace] is the full representation with embedded
// resource summaries, and [NamespaceList] wraps a slice of summaries. The
// [Error] type carries an [ErrorCode] that programs can branch on and a
// message for people, for API error responses.
//
// Every wire type has a corresponding media type constant following the
// pattern application/vnd.crucible.{name}.v0, used in HTTP Content-Type
// and Accept headers for format negotiation.
//
// The [Registry] interface defines the full set of CRUD operations across all
// entity types, including archive upload and download. A client implements it
// by calling a registry over HTTP, and a server implements it over its store.
//
// The package also provides that HTTP client ([Client]), version resolution
// ([ResolveVersion]), and pulling through a local archive cache ([Pull], with
// the cache in package cache). Pull takes a resource in a registry or a local
// package archive, and stores either in the cache under its digest. [Source]
// applies a default registry and namespace to references, and pulls and
// pushes resources through a local cache directory. Pushing creates the
// resource and version when needed.
//
// All wire types implement a Validate method that checks field constraints:
// name format, version string format, timestamp ordering, resource type,
// archive field consistency, digest format, and count bounds.
package registry
