package registry

import (
	"strings"
	"testing"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/spec/registry/cache"
)

func cachedTestCache(t *testing.T, refs ...string) *cache.Cache {
	t.Helper()
	c, err := cache.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	for i, r := range refs {
		if _, err := c.Put(r, strings.NewReader(strings.Repeat("x", i+1))); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestCached(t *testing.T) {
	c := cachedTestCache(t,
		"https://hub.example.com/acme/api 1.2.0 sha256:aaa",
		"https://hub.example.com/acme/api 2.0.0 sha256:bbb",
		"https://hub.example.com/acme/web 1.2.0 sha256:ccc",
		"https://other.example.com/acme/api 1.2.0 sha256:ddd",
		"file:///srv/api.tar.zst sha256:eee",
		"",
	)
	ref, err := reference.Parse("https://hub.example.com/acme/api ^1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := Cached(c, ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !strings.HasPrefix(entries[0].Reference, "https://hub.example.com/acme/api 1.2.0") {
		t.Errorf("Cached() = %+v, want only acme/api 1.2.0 from hub.example.com", entries)
	}
}

func TestCached_AnyRegistry(t *testing.T) {
	c := cachedTestCache(t,
		"https://hub.example.com/acme/api 1.2.0 sha256:aaa",
		"https://other.example.com/acme/api 1.3.0 sha256:bbb",
	)
	ref, err := reference.Parse("acme/api ^1.0.0", "service")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := Cached(c, ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("Cached() = %d entries, want 2", len(entries))
	}
}
