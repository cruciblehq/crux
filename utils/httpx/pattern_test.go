package httpx

import "testing"

func TestExpandPath(t *testing.T) {
	if got := ExpandPath("/a/{x}/b/{y}", "1", "2"); got != "/a/1/b/2" {
		t.Errorf("ExpandPath() = %q, want %q", got, "/a/1/b/2")
	}
}

func TestExpandPathEscapesSegments(t *testing.T) {
	if got := ExpandPath("/a/{x}", "b/c"); got != "/a/b%2Fc" {
		t.Errorf("ExpandPath() = %q, want %q", got, "/a/b%2Fc")
	}
}

func TestExpandPathMissingValue(t *testing.T) {
	if got := ExpandPath("/a/{x}/{y}", "1"); got != "/a/1/" {
		t.Errorf("ExpandPath() = %q, want %q", got, "/a/1/")
	}
}

func TestExpandPathNoVariables(t *testing.T) {
	if got := ExpandPath("/health", "1"); got != "/health" {
		t.Errorf("ExpandPath() = %q, want %q", got, "/health")
	}
}
