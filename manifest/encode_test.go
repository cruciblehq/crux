package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/codec"
)

func TestMergeMap(t *testing.T) {
	dst := map[string]any{"a": 1}
	src := map[string]any{"b": 2}
	got, err := mergeMap(dst, src)
	if err != nil {
		t.Fatalf("disjoint merge: %v", err)
	}
	if got["a"] != 1 || got["b"] != 2 {
		t.Fatalf("merged map = %v, want a=1 b=2", got)
	}

	if _, err := mergeMap(map[string]any{"x": 1}, map[string]any{"x": 2}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("mergeMap() = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestEncodeToMap(t *testing.T) {
	svc := &Service{
		Stages: Recipe{
			{From: "img"},
		},
		Entrypoint: []string{"/bin/app"},
	}
	m, err := encodeToMap(&codec.Codec{}, svc)
	if err != nil {
		t.Fatalf("encodeToMap(service): %v", err)
	}
	if _, ok := m["entrypoint"]; !ok {
		t.Fatalf("encoded service missing entrypoint: %v", m)
	}

	m, err = encodeToMap(&codec.Codec{}, &Route{Pattern: "/", Service: "api"})
	if err != nil {
		t.Fatalf("encodeToMap(route): %v", err)
	}
	if m["Pattern"] != "/" {
		t.Fatalf("encoded route = %v, want Pattern=/", m)
	}
}
