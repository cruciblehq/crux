package recipe

import (
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry"
)

func TestNewBuilder(t *testing.T) {
	src, err := registry.NewSource(reference.MustParseRegistry("http://reg"), "ns", "/cache", nil)
	if err != nil {
		t.Fatal(err)
	}

	b := NewBuilder(src, "/work", nil)
	if b == nil {
		t.Fatal("NewBuilder returned nil")
	}
	if b.src.Registry() != src.Registry() {
		t.Errorf("src registry = %q, want %q", b.src.Registry(), src.Registry())
	}
	if b.workdir != "/work" {
		t.Errorf("workdir = %q, want /work", b.workdir)
	}
	if b.agent != nil {
		t.Errorf("agent = %v, want nil", b.agent)
	}
}
