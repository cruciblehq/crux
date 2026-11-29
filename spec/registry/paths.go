package registry

import (
	"net/url"
	"strings"
)

// URL path patterns of the registry API.
//
// Each pattern names its variable segments in braces, in the form
// [net/http.ServeMux] accepts. Servers route on them, and clients build
// concrete paths from them with the path functions below.
const (
	PatternNamespaceList = "/namespaces"                                                             // Namespace collection.
	PatternNamespace     = "/namespaces/{namespace}"                                                 // One namespace.
	PatternResourceList  = "/namespaces/{namespace}/resources"                                       // Resources of a namespace.
	PatternResource      = "/namespaces/{namespace}/resources/{resource}"                            // One resource.
	PatternReleaseList   = "/namespaces/{namespace}/resources/{resource}/releases"                   // Releases of a resource.
	PatternRelease       = "/namespaces/{namespace}/resources/{resource}/releases/{version}"         // One release.
	PatternReleasePublic = "/namespaces/{namespace}/resources/{resource}/releases/{version}/public"  // Public state of one release.
	PatternArchive       = "/namespaces/{namespace}/resources/{resource}/releases/{version}/archive" // Archive of a release, for download.
)

// Names of the variable segments in the path patterns.
const (
	ParamNamespace = "namespace" // Namespace name.
	ParamResource  = "resource"  // Resource name.
	ParamVersion   = "version"   // Version of a release.
)

// Names of the query parameters that select a page of a list (see [Page]).
const (
	ParamCursor = "cursor" // Where the page starts.
	ParamLimit  = "limit"  // Most items in the page.
)

// Returns the path of the namespace collection.
func NamespaceListPath() string {
	return PatternNamespaceList
}

// Returns the path of namespace ns.
func NamespacePath(ns string) string {
	return expand(PatternNamespace, ns)
}

// Returns the path of the resources in namespace ns.
func ResourceListPath(ns string) string {
	return expand(PatternResourceList, ns)
}

// Returns the path of resource res in namespace ns.
func ResourcePath(ns, res string) string {
	return expand(PatternResource, ns, res)
}

// Returns the path of the releases of resource res.
func ReleaseListPath(ns, res string) string {
	return expand(PatternReleaseList, ns, res)
}

// Returns the path of the release of resource res at version ver.
func ReleasePath(ns, res, ver string) string {
	return expand(PatternRelease, ns, res, ver)
}

// Returns the path of the public state of the release at version ver.
func ReleasePublicPath(ns, res, ver string) string {
	return expand(PatternReleasePublic, ns, res, ver)
}

// Returns the path to download the archive of the release at version ver from.
func ArchivePath(ns, res, ver string) string {
	return expand(PatternArchive, ns, res, ver)
}

// Replaces the variable segments of pattern with values, in order.
//
// Each value is escaped as a single path segment.
func expand(pattern string, values ...string) string {
	segments := strings.Split(pattern, "/")
	next := 0
	for i, s := range segments {
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			segments[i] = url.PathEscape(values[next])
			next++
		}
	}
	return strings.Join(segments, "/")
}
