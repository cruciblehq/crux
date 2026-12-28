package agent

import (
	"strings"

	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xhttp"
)

// The wire contract's version.
//
// Used for compatibility between a client and the agent. Both sides exchange it
// during the handshake, and the client refuses an agent with an incompatible
// version.
const Version = "0"

// Default port the agent listens on.
const DefaultPort = 2789

// The agent protocol's URL path patterns.
//
// Each pattern names its variable segments in braces, in the form
// [net/http.ServeMux] accepts. Servers route on them, and clients build
// concrete paths from them with the path functions below.
const (
	PatternHealth               = "/health"                                            // The agent's health.
	PatternHandshake            = "/handshake"                                         // Compatibility check and agent identity.
	PatternEnroll               = "/enroll"                                            // Agent key and proof of identity.
	PatternCertify              = "/certify"                                           // Installation of the agent certificate.
	PatternLeaseList            = "/leases"                                            // Leases on the instance.
	PatternLease                = "/leases/{lease}"                                    // One lease.
	PatternLeaseImageList       = "/leases/{lease}/images"                             // Images a lease holds.
	PatternLeaseContainerList   = "/leases/{lease}/containers"                         // Containers a lease holds.
	PatternImage                = "/images/{image}"                                    // One image.
	PatternImageArchive         = "/images/{image}/archive"                            // An image's OCI archive.
	PatternImageFiles           = "/images/{image}/files"                              // Files in an image.
	PatternImageConfig          = "/images/{image}/config"                             // An image's configuration.
	PatternContainer            = "/containers/{container}"                            // One container.
	PatternContainerExec        = "/containers/{container}/exec"                       // Command executed in a container.
	PatternContainerFiles       = "/containers/{container}/files"                      // Files in a container.
	PatternContainerImageConfig = "/containers/{container}/image/config"               // Configuration of the image a container will commit.
	PatternContainerCommit      = "/containers/{container}/commit"                     // Commit of a container.
	PatternBlueprintList        = "/blueprints"                                        // Blueprints on the instance.
	PatternBlueprint            = "/blueprints/{namespace}/{resource}/{version}"       // One blueprint.
	PatternBlueprintStart       = "/blueprints/{namespace}/{resource}/{version}/start" // Start of a blueprint.
	PatternBlueprintStop        = "/blueprints/{namespace}/{resource}/{version}/stop"  // Stop of a blueprint.
	PatternBundleList           = "/bundles"                                           // Bundles the agent keeps.
	PatternBundle               = "/bundles/{digest}"                                  // One bundle.
)

// Names of the variable segments in the path patterns.
const (
	ParamLease     = "lease"     // A lease's identity.
	ParamImage     = "image"     // An image's identity.
	ParamContainer = "container" // A container's identity.
	ParamNamespace = "namespace" // A blueprint's namespace.
	ParamResource  = "resource"  // A blueprint's name in its namespace.
	ParamVersion   = "version"   // A blueprint's version.
	ParamDigest    = "digest"    // A bundle's digest.
)

// Name of the query parameter that holds the path of the files to read.
const QueryPath = "path"

// Returns the path of the agent's health.
func HealthPath() string {
	return PatternHealth
}

// Returns the handshake's path.
func HandshakePath() string {
	return PatternHandshake
}

// Returns the enrollment's path.
func EnrollPath() string {
	return PatternEnroll
}

// Returns the path of the agent certificate's installation.
func CertifyPath() string {
	return PatternCertify
}

// Returns the path of the leases on the instance.
func LeaseListPath() string {
	return PatternLeaseList
}

// Returns the path of lease id.
func LeasePath(id LeaseID) string {
	return xhttp.ExpandPath(PatternLease, string(id))
}

// Returns the path of the images lease id holds.
func LeaseImageListPath(id LeaseID) string {
	return xhttp.ExpandPath(PatternLeaseImageList, string(id))
}

// Returns the path of the containers lease id holds.
func LeaseContainerListPath(id LeaseID) string {
	return xhttp.ExpandPath(PatternLeaseContainerList, string(id))
}

// Returns the path of image id.
func ImagePath(id ImageID) string {
	return xhttp.ExpandPath(PatternImage, string(id))
}

// Returns the path of the OCI archive of image id.
func ImageArchivePath(id ImageID) string {
	return xhttp.ExpandPath(PatternImageArchive, string(id))
}

// Returns the path of the files in image id.
//
// The query parameter [QueryPath] selects the directory to read.
func ImageFilesPath(id ImageID) string {
	return xhttp.ExpandPath(PatternImageFiles, string(id))
}

// Returns the path of the configuration of image id.
func ImageConfigPath(id ImageID) string {
	return xhttp.ExpandPath(PatternImageConfig, string(id))
}

// Returns the path of container id.
func ContainerPath(id ContainerID) string {
	return xhttp.ExpandPath(PatternContainer, string(id))
}

// Returns the path that executes a command in container id.
func ContainerExecPath(id ContainerID) string {
	return xhttp.ExpandPath(PatternContainerExec, string(id))
}

// Returns the path of the files in container id.
func ContainerFilesPath(id ContainerID) string {
	return xhttp.ExpandPath(PatternContainerFiles, string(id))
}

// Returns the path of the configuration of the image container id will commit.
func ContainerImageConfigPath(id ContainerID) string {
	return xhttp.ExpandPath(PatternContainerImageConfig, string(id))
}

// Returns the path that commits container id.
func ContainerCommitPath(id ContainerID) string {
	return xhttp.ExpandPath(PatternContainerCommit, string(id))
}

// Returns the path of the blueprints on the instance.
func BlueprintListPath() string {
	return PatternBlueprintList
}

// Returns the path of blueprint id.
func BlueprintPath(id bundle.BlueprintID) string {
	return xhttp.ExpandPath(PatternBlueprint, blueprintSegments(id)...)
}

// Returns the path that starts blueprint id.
func BlueprintStartPath(id bundle.BlueprintID) string {
	return xhttp.ExpandPath(PatternBlueprintStart, blueprintSegments(id)...)
}

// Returns the path that stops blueprint id.
func BlueprintStopPath(id bundle.BlueprintID) string {
	return xhttp.ExpandPath(PatternBlueprintStop, blueprintSegments(id)...)
}

// Returns the path of the bundles the agent keeps.
func BundleListPath() string {
	return PatternBundleList
}

// Returns the path of the bundle with digest.
func BundlePath(digest string) string {
	return xhttp.ExpandPath(PatternBundle, digest)
}

// Returns the blueprint's namespace, name, and version, the values of the
// variable segments of a blueprint path.
//
// A valid blueprint name is "namespace/name". A name without a slash gives an
// empty namespace.
func blueprintSegments(id bundle.BlueprintID) []string {
	ns, name, ok := strings.Cut(id.Name, "/")
	if !ok {
		ns, name = "", ns
	}
	return []string{ns, name, id.Version}
}
