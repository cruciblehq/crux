package agent

import (
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
)

func TestLeasePath(t *testing.T) {
	if got := LeasePath("l1"); got != "/leases/l1" {
		t.Errorf("LeasePath() = %q, want %q", got, "/leases/l1")
	}
}

func TestLeaseImageListPath(t *testing.T) {
	if got := LeaseImageListPath("l1"); got != "/leases/l1/images" {
		t.Errorf("LeaseImageListPath() = %q, want %q", got, "/leases/l1/images")
	}
}

func TestLeaseContainerListPath(t *testing.T) {
	if got := LeaseContainerListPath("l1"); got != "/leases/l1/containers" {
		t.Errorf("LeaseContainerListPath() = %q, want %q", got, "/leases/l1/containers")
	}
}

func TestImagePath(t *testing.T) {
	if got := ImagePath("sha256:abc"); got != "/images/sha256:abc" {
		t.Errorf("ImagePath() = %q, want %q", got, "/images/sha256:abc")
	}
}

func TestImageArchivePath(t *testing.T) {
	if got := ImageArchivePath("sha256:abc"); got != "/images/sha256:abc/archive" {
		t.Errorf("ImageArchivePath() = %q, want %q", got, "/images/sha256:abc/archive")
	}
}

func TestImageFilesPath(t *testing.T) {
	if got := ImageFilesPath("sha256:abc"); got != "/images/sha256:abc/files" {
		t.Errorf("ImageFilesPath() = %q, want %q", got, "/images/sha256:abc/files")
	}
}

func TestImageConfigPath(t *testing.T) {
	if got := ImageConfigPath("sha256:abc"); got != "/images/sha256:abc/config" {
		t.Errorf("ImageConfigPath() = %q, want %q", got, "/images/sha256:abc/config")
	}
}

func TestContainerPath(t *testing.T) {
	if got := ContainerPath("c1"); got != "/containers/c1" {
		t.Errorf("ContainerPath() = %q, want %q", got, "/containers/c1")
	}
}

func TestContainerPath_Escaped(t *testing.T) {
	if got := ContainerPath("a/b"); got != "/containers/a%2Fb" {
		t.Errorf("ContainerPath() = %q, want %q", got, "/containers/a%2Fb")
	}
}

func TestContainerStartPath(t *testing.T) {
	if got := ContainerStartPath("c1"); got != "/containers/c1/start" {
		t.Errorf("ContainerStartPath() = %q, want %q", got, "/containers/c1/start")
	}
}

func TestContainerStopPath(t *testing.T) {
	if got := ContainerStopPath("c1"); got != "/containers/c1/stop" {
		t.Errorf("ContainerStopPath() = %q, want %q", got, "/containers/c1/stop")
	}
}

func TestContainerExecPath(t *testing.T) {
	if got := ContainerExecPath("c1"); got != "/containers/c1/exec" {
		t.Errorf("ContainerExecPath() = %q, want %q", got, "/containers/c1/exec")
	}
}

func TestContainerFilesPath(t *testing.T) {
	if got := ContainerFilesPath("c1"); got != "/containers/c1/files" {
		t.Errorf("ContainerFilesPath() = %q, want %q", got, "/containers/c1/files")
	}
}

func TestContainerImageConfigPath(t *testing.T) {
	if got := ContainerImageConfigPath("c1"); got != "/containers/c1/image/config" {
		t.Errorf("ContainerImageConfigPath() = %q, want %q", got, "/containers/c1/image/config")
	}
}

func TestContainerCommitPath(t *testing.T) {
	if got := ContainerCommitPath("c1"); got != "/containers/c1/commit" {
		t.Errorf("ContainerCommitPath() = %q, want %q", got, "/containers/c1/commit")
	}
}

func TestBlueprintPath(t *testing.T) {
	id := manifest.BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}
	if got := BlueprintPath(id); got != "/blueprints/acme/shop/1.0.0" {
		t.Errorf("BlueprintPath() = %q, want %q", got, "/blueprints/acme/shop/1.0.0")
	}
}

func TestBlueprintPath_NoNamespace(t *testing.T) {
	id := manifest.BlueprintID{
		Name:    "shop",
		Version: "1.0.0",
	}
	if got := BlueprintPath(id); got != "/blueprints//shop/1.0.0" {
		t.Errorf("BlueprintPath() = %q, want %q", got, "/blueprints//shop/1.0.0")
	}
}

func TestBlueprintStartPath(t *testing.T) {
	id := manifest.BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}
	if got := BlueprintStartPath(id); got != "/blueprints/acme/shop/1.0.0/start" {
		t.Errorf("BlueprintStartPath() = %q, want %q", got, "/blueprints/acme/shop/1.0.0/start")
	}
}

func TestBlueprintStopPath(t *testing.T) {
	id := manifest.BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}
	if got := BlueprintStopPath(id); got != "/blueprints/acme/shop/1.0.0/stop" {
		t.Errorf("BlueprintStopPath() = %q, want %q", got, "/blueprints/acme/shop/1.0.0/stop")
	}
}

func TestPackagePath(t *testing.T) {
	if got := PackagePath("sha256:abc"); got != "/packages/sha256:abc" {
		t.Errorf("PackagePath() = %q, want %q", got, "/packages/sha256:abc")
	}
}
