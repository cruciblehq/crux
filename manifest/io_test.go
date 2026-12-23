package manifest

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestAs(t *testing.T) {
	m := validManifest()
	svc, err := As[*Service](&m)
	if err != nil {
		t.Fatalf("As[*Service]: %v", err)
	}
	if len(svc.Entrypoint) == 0 {
		t.Fatal("asserted service missing entrypoint")
	}
	if _, err := As[*Runtime](&m); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("As[*Runtime] = %v, want %v", err, ErrInvalidManifest)
	}
}

func TestManifestEncodeDecodeRoundTrip(t *testing.T) {
	m := validManifest()
	var buf bytes.Buffer
	if err := Encode(&buf, &m); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("round-tripped manifest invalid: %v", err)
	}
	if _, err := As[*Service](got); err != nil {
		t.Fatalf("round-tripped config type: %v", err)
	}
}

func TestManifestDecodeError(t *testing.T) {
	if _, err := Decode(strings.NewReader("version: [")); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("Decode(malformed) = %v, want %v", err, ErrInvalidManifest)
	}
}
