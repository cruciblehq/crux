package agent

import (
	"strings"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Version of the wire contract.
//
// Used for compatibility between a client and the agent. Both sides exchange it
// during the handshake, and the client refuses an agent with an incompatible
// version.
const Version = "0"

// Default port the agent listens on.
const DefaultPort = 2789

// URL path patterns of the agent protocol.
//
// Each pattern names its variable segments in braces, in the form
// [net/http.ServeMux] accepts. Servers route on them, and clients build
// concrete paths from them with the path functions below.
const (
	PatternHealth               = "/health"                                            // Health of the agent.
	PatternHandshake            = "/handshake"                                         // Compatibility check and agent identity.
	PatternEnroll               = "/enroll"                                            // Agent key and proof of identity.
	PatternCertify              = "/certify"                                           // Installation of the agent certificate.
	PatternLeaseList            = "/leases"                                            // Leases on the instance.
	PatternLease                = "/leases/{lease}"                                    // One lease.
	PatternLeaseImageList       = "/leases/{lease}/images"                             // Images a lease holds.
	PatternLeaseContainerList   = "/leases/{lease}/containers"                         // Containers a lease holds.
	PatternImage                = "/images/{image}"                                    // One image.
	PatternImageArchive         = "/images/{image}/archive"                            // OCI archive of an image.
	PatternImageFiles           = "/images/{image}/files"                              // Files in an image.
	PatternImageConfig          = "/images/{image}/config"                             // Config of an image.
	PatternContainer            = "/containers/{container}"                            // One container.
	PatternContainerStart       = "/containers/{container}/start"                      // Start of a container.
	PatternContainerStop        = "/containers/{container}/stop"                       // Stop of a container.
	PatternContainerExec        = "/containers/{container}/exec"                       // Command executed in a container.
	PatternContainerFiles       = "/containers/{container}/files"                      // Files in a container.
	PatternContainerImageConfig = "/containers/{container}/image/config"               // Config of the image a container will commit.
	PatternContainerCommit      = "/containers/{container}/commit"                     // Commit of a container.
	PatternBlueprintList        = "/blueprints"                                        // Blueprints on the instance.
	PatternBlueprint            = "/blueprints/{namespace}/{resource}/{version}"       // One blueprint.
	PatternBlueprintStart       = "/blueprints/{namespace}/{resource}/{version}/start" // Start of a blueprint.
	PatternBlueprintStop        = "/blueprints/{namespace}/{resource}/{version}/stop"  // Stop of a blueprint.
	PatternPackageList          = "/packages"                                          // Package archives the agent keeps.
	PatternPackage              = "/packages/{digest}"                                 // One package archive.
)

// Names of the variable segments in the path patterns.
const (
	ParamLease     = "lease"     // Identity of a lease.
	ParamImage     = "image"     // Identity of an image.
	ParamContainer = "container" // Identity of a container.
	ParamNamespace = "namespace" // Namespace of a blueprint.
	ParamResource  = "resource"  // Name of a blueprint in its namespace.
	ParamVersion   = "version"   // Version of a blueprint.
	ParamDigest    = "digest"    // Digest of a package archive.
)

// Name of the query parameter that holds the path of the files to read.
const QueryPath = "path"

// Returns the path of the health of the agent.
func HealthPath() string {
	return PatternHealth
}

// Returns the path of the handshake.
func HandshakePath() string {
	return PatternHandshake
}

// Returns the path of the enrollment.
func EnrollPath() string {
	return PatternEnroll
}

// Returns the path of the installation of the agent certificate.
func CertifyPath() string {
	return PatternCertify
}

// Returns the path of the leases on the instance.
func LeaseListPath() string {
	return PatternLeaseList
}

// Returns the path of lease id.
func LeasePath(id LeaseID) string {
	return httpx.ExpandPath(PatternLease, string(id))
}

// Returns the path of the images lease id holds.
func LeaseImageListPath(id LeaseID) string {
	return httpx.ExpandPath(PatternLeaseImageList, string(id))
}

// Returns the path of the containers lease id holds.
func LeaseContainerListPath(id LeaseID) string {
	return httpx.ExpandPath(PatternLeaseContainerList, string(id))
}

// Returns the path of image id.
func ImagePath(id ImageID) string {
	return httpx.ExpandPath(PatternImage, string(id))
}

// Returns the path of the OCI archive of image id.
func ImageArchivePath(id ImageID) string {
	return httpx.ExpandPath(PatternImageArchive, string(id))
}

// Returns the path of the files in image id.
//
// The query parameter [QueryPath] selects the directory to read.
func ImageFilesPath(id ImageID) string {
	return httpx.ExpandPath(PatternImageFiles, string(id))
}

// Returns the path of the config of image id.
func ImageConfigPath(id ImageID) string {
	return httpx.ExpandPath(PatternImageConfig, string(id))
}

// Returns the path of container id.
func ContainerPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainer, string(id))
}

// Returns the path that starts container id.
func ContainerStartPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerStart, string(id))
}

// Returns the path that stops container id.
func ContainerStopPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerStop, string(id))
}

// Returns the path that executes a command in container id.
func ContainerExecPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerExec, string(id))
}

// Returns the path of the files in container id.
func ContainerFilesPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerFiles, string(id))
}

// Returns the path of the config of the image container id will commit.
func ContainerImageConfigPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerImageConfig, string(id))
}

// Returns the path that commits container id.
func ContainerCommitPath(id ContainerID) string {
	return httpx.ExpandPath(PatternContainerCommit, string(id))
}

// Returns the path of the blueprints on the instance.
func BlueprintListPath() string {
	return PatternBlueprintList
}

// Returns the path of blueprint id.
func BlueprintPath(id manifest.BlueprintID) string {
	return httpx.ExpandPath(PatternBlueprint, blueprintSegments(id)...)
}

// Returns the path that starts blueprint id.
func BlueprintStartPath(id manifest.BlueprintID) string {
	return httpx.ExpandPath(PatternBlueprintStart, blueprintSegments(id)...)
}

// Returns the path that stops blueprint id.
func BlueprintStopPath(id manifest.BlueprintID) string {
	return httpx.ExpandPath(PatternBlueprintStop, blueprintSegments(id)...)
}

// Returns the path of the package archives the agent keeps.
func PackageListPath() string {
	return PatternPackageList
}

// Returns the path of the package archive with digest.
func PackagePath(digest string) string {
	return httpx.ExpandPath(PatternPackage, digest)
}

// Returns the namespace, the name, and the version of blueprint id, the
// values of the variable segments of a blueprint path.
//
// The name of a valid blueprint is "namespace/name". A name without a slash
// gives an empty namespace.
func blueprintSegments(id manifest.BlueprintID) []string {
	ns, name, ok := strings.Cut(id.Name, "/")
	if !ok {
		ns, name = "", ns
	}
	return []string{ns, name, id.Version}
}
