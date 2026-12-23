package resource

import (
	"bytes"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

func TestPush_BlueprintWithLocalResource(t *testing.T) {
	src, err := registry.NewSource(reference.MustParseRegistry("http://127.0.0.1:1"), "ns", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "ns/shop",
			Version: "1.0.0",
		},
		Config: &manifest.Blueprint{
			Services: []manifest.ServiceRef{
				{Ref: manifest.Ref{ID: "api", Ref: "file:dist/api.tar.zst"}},
			},
		},
	}
	if err := Push(t.Context(), src, m, bytes.NewReader(nil)); !errors.Is(err, manifest.ErrNotPortable) {
		t.Errorf("Push() = %v, want %v", err, manifest.ErrNotPortable)
	}
}
