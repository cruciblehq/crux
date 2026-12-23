package client

import (
	"testing"

	"github.com/cruciblehq/crux/manifest/bundle"
)

func TestSubjectNames(t *testing.T) {
	s := subject{
		lease:     "l1",
		image:     "sha256:abc",
		path:      "/etc",
		container: "c1",
	}
	if got := s.leaseName(); got != "l1" {
		t.Errorf("leaseName() = %q, want %q", got, "l1")
	}
	if got := s.imageName(); got != "sha256:abc" {
		t.Errorf("imageName() = %q, want %q", got, "sha256:abc")
	}
	if got := s.pathName(); got != "/etc" {
		t.Errorf("pathName() = %q, want %q", got, "/etc")
	}
	if got := s.containerName(); got != "c1" {
		t.Errorf("containerName() = %q, want %q", got, "c1")
	}
}

func TestSubjectBlueprintName(t *testing.T) {
	s := subject{
		blueprint: bundle.BlueprintID{
			Name:    "acme/shop",
			Version: "1.0.0",
		},
	}
	if got := s.blueprintName(); got != "acme/shop 1.0.0" {
		t.Errorf("blueprintName() = %q, want %q", got, "acme/shop 1.0.0")
	}
}

func TestSubjectEmpty(t *testing.T) {
	var s subject
	if s.leaseName() != "" || s.imageName() != "" || s.pathName() != "" || s.containerName() != "" || s.blueprintName() != "" {
		t.Error("an empty subject names something")
	}
}
