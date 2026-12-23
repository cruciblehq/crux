package containerd

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"testing"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

func entryNames(entries map[string]ocispec.Descriptor) []string {
	return slices.Sorted(maps.Keys(entries))
}

func TestCollectLayerEntriesLastLayerWins(t *testing.T) {
	cs := contentStore(t)
	lower := putLayer(t, cs, tarEntry{"etc/", ""}, tarEntry{"etc/a", "lower"}, tarEntry{"etc/b", "lower"})
	upper := putLayer(t, cs, tarEntry{"etc/a", "upper"})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{lower, upper}, "/etc")
	if err != nil {
		t.Fatalf("collectLayerEntries() = %v", err)
	}
	if got, want := entryNames(entries), []string{"/etc", "/etc/a", "/etc/b"}; !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if entries["/etc/a"].Digest != upper.Digest {
		t.Errorf("/etc/a is from %s, want the upper layer %s", entries["/etc/a"].Digest, upper.Digest)
	}
	if entries["/etc/b"].Digest != lower.Digest {
		t.Errorf("/etc/b is from %s, want the lower layer %s", entries["/etc/b"].Digest, lower.Digest)
	}
}

func TestCollectLayerEntriesOnlyUnderSource(t *testing.T) {
	cs := contentStore(t)
	layer := putLayer(t, cs, tarEntry{"etc/a", "1"}, tarEntry{"etcetera", "2"}, tarEntry{"usr/a", "3"})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{layer}, "/etc/")
	if err != nil {
		t.Fatalf("collectLayerEntries() = %v", err)
	}
	if got, want := entryNames(entries), []string{"/etc/a"}; !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestCollectLayerEntriesSourceMissing(t *testing.T) {
	cs := contentStore(t)
	layer := putLayer(t, cs, tarEntry{"usr/a", "1"})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{layer}, "/etc")
	if err != nil || len(entries) != 0 {
		t.Errorf("collectLayerEntries() = %v, %v, want no entries and nil", entryNames(entries), err)
	}
}

func TestCollectLayerEntriesWhiteout(t *testing.T) {
	cs := contentStore(t)
	lower := putLayer(t, cs, tarEntry{"etc/a", "1"}, tarEntry{"etc/b", "2"})
	upper := putLayer(t, cs, tarEntry{"etc/.wh.a", ""})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{lower, upper}, "/etc")
	if err != nil {
		t.Fatalf("collectLayerEntries() = %v", err)
	}
	if got, want := entryNames(entries), []string{"/etc/b"}; !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestCollectLayerEntriesWhiteoutDirectory(t *testing.T) {
	cs := contentStore(t)
	lower := putLayer(t, cs, tarEntry{"etc/d/", ""}, tarEntry{"etc/d/x", "1"}, tarEntry{"etc/b", "2"})
	upper := putLayer(t, cs, tarEntry{"etc/.wh.d", ""})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{lower, upper}, "/etc")
	if err != nil {
		t.Fatalf("collectLayerEntries() = %v", err)
	}
	if got, want := entryNames(entries), []string{"/etc/b"}; !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestCollectLayerEntriesOpaqueWhiteout(t *testing.T) {
	cs := contentStore(t)
	lower := putLayer(t, cs, tarEntry{"etc/", ""}, tarEntry{"etc/a", "1"}, tarEntry{"etc/b", "2"})
	upper := putLayer(t, cs, tarEntry{"etc/", ""}, tarEntry{"etc/.wh..wh..opq", ""}, tarEntry{"etc/c", "3"})
	entries, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{lower, upper}, "/etc")
	if err != nil {
		t.Fatalf("collectLayerEntries() = %v", err)
	}
	// The opaque whiteout hides only the lower layers, so the upper layer's /etc stays.
	if got, want := entryNames(entries), []string{"/etc", "/etc/c"}; !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if entries["/etc"].Digest != upper.Digest {
		t.Errorf("/etc is from %s, want the upper layer %s", entries["/etc"].Digest, upper.Digest)
	}
}

func TestCollectLayerEntriesMissingLayer(t *testing.T) {
	missing := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    digest.FromString("missing"),
		Size:      7,
	}
	_, err := collectLayerEntries(context.Background(), contentStore(t), []ocispec.Descriptor{missing}, "/")
	if !errors.Is(err, ErrContainer) {
		t.Errorf("collectLayerEntries() = %v, want %v", err, ErrContainer)
	}
}

func TestCollectLayerEntriesInvalidTar(t *testing.T) {
	cs := contentStore(t)
	layer := putBlob(t, cs, ocispec.MediaTypeImageLayer, bytes.Repeat([]byte("x"), 1024))
	_, err := collectLayerEntries(context.Background(), cs, []ocispec.Descriptor{layer}, "/")
	if !errors.Is(err, ErrContainer) {
		t.Errorf("collectLayerEntries() = %v, want %v", err, ErrContainer)
	}
}

func TestPathUnder(t *testing.T) {
	if !pathUnder("/etc", "/etc") {
		t.Error("pathUnder(/etc, /etc) = false, want true")
	}
	if !pathUnder("/etc/a/b", "/etc") {
		t.Error("pathUnder(/etc/a/b, /etc) = false, want true")
	}
	if !pathUnder("/etc", "/") {
		t.Error("pathUnder(/etc, /) = false, want true")
	}
	if pathUnder("/etcetera", "/etc") {
		t.Error("pathUnder(/etcetera, /etc) = true, want false")
	}
	if pathUnder("/etc", "/etc/a") {
		t.Error("pathUnder(/etc, /etc/a) = true, want false")
	}
}

func TestNamesIn(t *testing.T) {
	a := ocispec.Descriptor{Digest: digest.FromString("a")}
	b := ocispec.Descriptor{Digest: digest.FromString("b")}
	entries := map[string]ocispec.Descriptor{
		"/x": a,
		"/y": b,
		"/z": a,
	}
	if got, want := slices.Sorted(maps.Keys(namesIn(entries, a))), []string{"/x", "/z"}; !slices.Equal(got, want) {
		t.Errorf("namesIn() = %v, want %v", got, want)
	}
}

func TestStreamAllEntries(t *testing.T) {
	cs := contentStore(t)
	lower := putLayer(t, cs, tarEntry{"etc/a", "lower"}, tarEntry{"etc/b", "lower"}, tarEntry{"usr/a", "lower"})
	upper := putLayer(t, cs, tarEntry{"etc/a", "upper"})
	layers := []ocispec.Descriptor{lower, upper}
	entries, err := collectLayerEntries(context.Background(), cs, layers, "/etc")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := streamAllEntries(context.Background(), cs, layers, entries, &buf); err != nil {
		t.Fatalf("streamAllEntries() = %v", err)
	}
	got := map[string]string{}
	tr := tar.NewReader(&buf)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		got[hdr.Name] = string(data)
	}
	want := map[string]string{
		"/etc/a": "upper",
		"/etc/b": "lower",
	}
	if !maps.Equal(got, want) {
		t.Errorf("streamed = %v, want %v", got, want)
	}
}

func TestStreamAllEntriesMissingLayer(t *testing.T) {
	missing := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    digest.FromString("missing"),
		Size:      7,
	}
	entries := map[string]ocispec.Descriptor{"/a": missing}
	err := streamAllEntries(context.Background(), contentStore(t), []ocispec.Descriptor{missing}, entries, io.Discard)
	if !errors.Is(err, ErrContainer) {
		t.Errorf("streamAllEntries() = %v, want %v", err, ErrContainer)
	}
}
