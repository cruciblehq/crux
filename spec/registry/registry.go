package registry

import (
	"context"
	"io"
)

// Interface for artifact registry operations.
//
// Provides hierarchical retrieval of artifact releases organized into
// namespaces and resources, and compressed archive distribution. Releases
// are private until made public. A private release can be removed or made
// public. A public release is final. Every operation takes a context for
// cancellation and timeouts. Lists come one [Page] at a time, with order.
// A list response holds a cursor for the next page, which is empty on the
// last page. A page that is not valid fails with [ErrorCodeBadRequest], and
// so does a cursor that the registry did not issue.
type Registry interface {

	// Creates namespace.
	//
	// The name must be a valid namespace ([reference.ValidateNamespace]). The
	// description may be empty. Fails with [ErrorCodeNamespaceExists] if the
	// namespace exists. Returns the created namespace with no resources.
	CreateNamespace(ctx context.Context, namespace string, info NamespaceInfo) (*Namespace, error)

	// Reads namespace metadata.
	//
	// Returns the namespace with its resource count, but not its resources.
	// List them with ListResources. Fails with [ErrorCodeNotFound] if the
	// namespace does not exist.
	ReadNamespace(ctx context.Context, namespace string) (*Namespace, error)

	// Changes the description of a namespace.
	//
	// The name cannot change. The update sets the namespace's UpdatedAt but does
	// not touch its resources or their timestamps. The response is the updated
	// namespace. If the namespace does not exist, the operation fails with
	// [ErrorCodeNotFound].
	UpdateNamespace(ctx context.Context, namespace string, update NamespaceUpdate) (*Namespace, error)

	// Permanently removes a namespace.
	//
	// A namespace that has resources cannot be removed and fails with
	// [ErrorCodeNamespaceNotEmpty]. Fails with [ErrorCodeNotFound] if the
	// namespace does not exist, so removing a namespace twice fails.
	RemoveNamespace(ctx context.Context, namespace string) error

	// Lists one page of namespaces.
	//
	// Namespaces are ordered by name. The list is empty if none exist. Fails
	// with [ErrorCodeBadRequest] if the page is not valid or its cursor was
	// not issued by the registry.
	ListNamespaces(ctx context.Context, page Page) (*NamespaceList, error)

	// Creates resource in namespace.
	//
	// The name must be a valid resource name ([reference.ValidateName]). Fails
	// with [ErrorCodeResourceExists] if the resource exists, and with
	// [ErrorCodeNotFound] if the namespace does not exist. Returns the created
	// resource with no releases.
	CreateResource(ctx context.Context, namespace, resource string, info ResourceInfo) (*Resource, error)

	// Reads resource metadata.
	//
	// Returns the resource with its release count and the version of its
	// highest public release, but not its releases. List them with
	// ListReleases. Fails with [ErrorCodeNotFound] if the namespace or resource
	// does not exist.
	ReadResource(ctx context.Context, namespace, resource string) (*Resource, error)

	// Changes the description of a resource.
	//
	// The name and type cannot change. The update sets the resource's UpdatedAt
	// but does not touch its releases. The response is the updated resource.
	// If the namespace or resource does not exist, the operation fails with
	// [ErrorCodeNotFound].
	UpdateResource(ctx context.Context, namespace, resource string, update ResourceUpdate) (*Resource, error)

	// Permanently removes a resource.
	//
	// A resource that has releases cannot be removed and fails with
	// [ErrorCodeResourceNotEmpty]. Fails with [ErrorCodeNotFound] if the
	// namespace or resource does not exist, so removing a resource twice
	// fails.
	RemoveResource(ctx context.Context, namespace, resource string) error

	// Lists one page of the resources in a namespace.
	//
	// Resources are ordered by name. The list is empty if the namespace has no
	// resources. Fails with [ErrorCodeNotFound] if the namespace does not
	// exist, and with [ErrorCodeBadRequest] if the page is not valid or its
	// cursor was not issued by the registry.
	ListResources(ctx context.Context, namespace string, page Page) (*ResourceList, error)

	// Reads release metadata with archive details.
	//
	// Returns the complete release including archive size and digest. Fails
	// with [ErrorCodeNotFound] if the namespace, resource, or release does not
	// exist.
	ReadRelease(ctx context.Context, namespace, resource, version string) (*Release, error)

	// Makes a private release public.
	//
	// This cannot be undone. A public release is final and cannot be removed.
	// Fails with [ErrorCodeReleasePublic] if the release is already public,
	// [ErrorCodeBadRequest] for a prerelease version,
	// [ErrorCodeReleaseSuperseded] if a public release with the same major and
	// minor has a higher version, and [ErrorCodeNotFound] if the release does
	// not exist. Returns the release.
	MakeReleasePublic(ctx context.Context, namespace, resource, version string) (*Release, error)

	// Permanently removes a release.
	//
	// A public release cannot be removed and fails with [ErrorCodeReleasePublic].
	// Fails with [ErrorCodeNotFound] if the namespace, resource, or release
	// does not exist, so removing a release twice fails.
	RemoveRelease(ctx context.Context, namespace, resource, version string) error

	// Lists one page of the releases of a resource.
	//
	// Releases are ordered by creation time, then by version. The list is
	// empty if the resource has no releases. Fails with [ErrorCodeNotFound]
	// if the namespace or resource does not exist, and with
	// [ErrorCodeBadRequest] if the page is not valid or its cursor was not
	// issued by the registry.
	ListReleases(ctx context.Context, namespace, resource string, page Page) (*ReleaseList, error)

	// Creates the release at version from info and its archive.
	//
	// Over HTTP, the request body has two parts: info as the message, then
	// the archive as data. The release is created private, with the archive
	// as its one build. A release never exists without its archive. Fails
	// with [ErrorCodeReleaseExists] if the resource has a release with this
	// version, even when the archive is the same, with
	// [ErrorCodeReleaseSuperseded] if a public release with the same major and
	// minor has a higher version, and with [ErrorCodeNotFound] if the
	// namespace or resource does not exist. When creation fails, nothing is
	// recorded. The digest is the SHA-256 of the archive data. Returns the
	// created release.
	CreateRelease(ctx context.Context, namespace, resource, version string, info ReleaseInfo, archive io.Reader) (*Release, error)

	// Downloads the archive of a release.
	//
	// Returns a reader for the archive data. The caller is responsible for
	// closing the reader. Fails with [ErrorCodeNotFound] if the namespace,
	// resource, or release does not exist.
	DownloadArchive(ctx context.Context, namespace, resource, version string) (io.ReadCloser, error)
}
