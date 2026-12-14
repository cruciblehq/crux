// Package registry defines the data types, interface, and validation rules for
// the Crucible artifact registry.
//
// The registry organizes artifacts into a three-level hierarchy: namespaces
// contain resources, resources contain releases. A release is the record of a
// resource at one version, and holds the compressed archive of one build.
// Releases are private until made public. A private release can be removed or
// made public. A public release is final.
//
// Each entity in the hierarchy is represented by several types. Info types
// carry the properties a client sets when creating an entity. Update types
// carry the properties a client can change. Entity types are what reads
// return. They hold counts of their children, but not the children, which
// are listed one [Page] at a time. List types hold one page of entities and
// the cursor of the next page. For example, [NamespaceInfo] carries the
// fields for creating a namespace, [NamespaceUpdate] carries the fields for
// updating one, [Namespace] is the namespace with its resource count, and
// [NamespaceList] holds one page of namespaces. The [Error] type carries an
// [ErrorCode] that programs can branch on and a message for people, for API
// error responses.
//
// Every wire type has a corresponding media type constant following the
// pattern application/vnd.crucible.registry.{name}.v0, used in HTTP
// Content-Type and Accept headers for format negotiation.
//
// The [Registry] interface defines the operations on all entity types. A
// client implements it by calling a registry over HTTP, and a server
// implements it over its store. Over HTTP, the path names the entity, and a
// body never does. Each method has one meaning:
//
//	GET    /namespaces                    list namespaces
//	PUT    /namespaces/{namespace}        create, with a NamespaceInfo body
//	GET    /namespaces/{namespace}        read
//	PATCH  /namespaces/{namespace}        change, with a NamespaceUpdate body
//	DELETE /namespaces/{namespace}        remove
//
// Resources follow the same pattern under {namespace}/resources/{resource},
// with ResourceInfo and ResourceUpdate bodies. Releases live under
// {resource}/releases/{version}. PUT on a release creates it, with a multipart
// body: a ReleaseInfo message part, then the archive as a data part. A release
// has no PATCH. PUT on {version}/public makes it public, and GET on
// {version}/archive downloads its archive. A PUT that creates fails if the
// entity exists, and answers 201 with a Location header. A GET or DELETE of an
// entity that does not exist fails with [ErrorCodeNotFound]. Collections only
// support GET, which takes the [ParamCursor] and [ParamLimit] query parameters
// of a [Page].
//
// The package also provides that HTTP client ([Client]), release resolution
// ([ResolveRelease]), and pulling through a local archive cache ([Pull], with
// the cache in package cache). Pull takes a resource in a registry or a local
// package archive, and stores either in the cache under its digest. [Source]
// applies a default registry and namespace to references, and pulls and pushes
// resources through a local cache directory. Pushing creates the resource when
// needed, and always creates the release.
//
// All wire types implement a Validate method that checks field constraints:
// name format, version format, timestamp ordering, resource type (lowercase
// letters only, as [reference.ValidateType] checks), archive size, digest
// format, and count bounds.
package registry
