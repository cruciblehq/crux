package blueprint

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

func TestResourceSetRead(t *testing.T) {
	src := unreachableSource(t)
	ref, err := src.Parse(string(manifest.TypeInterface), "crucible/postgres ^0.3")
	if err != nil {
		t.Fatal(err)
	}
	// The resource is already in the set, so nothing is read from the unreachable registry.
	s := resourceSet{
		ref.String(): &registry.Resource{Type: "service"},
	}
	got, err := s.read(t.Context(), src, ref)
	if err != nil {
		t.Fatalf("read() = %v", err)
	}
	if got.Type != "service" {
		t.Errorf("Type = %q, want %q", got.Type, "service")
	}
}

func TestResourceSetReadUnreachable(t *testing.T) {
	src := unreachableSource(t)
	ref, err := src.Parse(string(manifest.TypeInterface), "crucible/postgres ^0.3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (resourceSet{}).read(t.Context(), src, ref); !errors.Is(err, ErrBuildPlan) {
		t.Errorf("read() = %v, want %v", err, ErrBuildPlan)
	}
}
