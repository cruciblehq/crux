package resource

import (
	"bytes"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
)

func TestPush_BlueprintWithLocalResource(t *testing.T) {
	src, err := registry.NewSource(reference.MustParseRegistry("http://127.0.0.1:1"), "ns", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := manifest.Manifest{
		Config: &manifest.Blueprint{
			Services: []manifest.Ref{
				{ID: "api", Ref: "file:dist/api.tar.zst"},
			},
		},
	}
	if err := Push(t.Context(), src, m, bytes.NewReader(nil)); !errors.Is(err, manifest.ErrNotPortable) {
		t.Errorf("Push() = %v, want %v", err, manifest.ErrNotPortable)
	}
}
