package registry

import (
	"errors"
	"testing"
)

func validRelease() Release {
	return Release{
		Namespace: "my-namespace",
		Resource:  "my-resource",
		Version:   "1.0.0",
		Size:      1024,
		Digest:    "sha256:abc123",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
}

func TestRelease_Validate_Valid(t *testing.T) {
	r := validRelease()
	if err := r.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRelease_Validate_Invalid_Namespace(t *testing.T) {
	r := validRelease()
	r.Namespace = ""
	err := r.Validate()
	if !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("expected ErrInvalidRelease, got %v", err)
	}
}

func TestRelease_Validate_Invalid_Resource(t *testing.T) {
	r := validRelease()
	r.Resource = ""
	err := r.Validate()
	if !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("expected ErrInvalidRelease, got %v", err)
	}
}

func TestRelease_Validate_Invalid_Version(t *testing.T) {
	r := validRelease()
	r.Version = "bad"
	err := r.Validate()
	if !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("expected ErrInvalidRelease, got %v", err)
	}
}

func TestRelease_Validate_Invalid_ZeroSize(t *testing.T) {
	r := validRelease()
	r.Size = 0
	if err := r.Validate(); !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRelease)
	}
}

func TestRelease_Validate_Invalid_NegativeSize(t *testing.T) {
	r := validRelease()
	r.Size = -1
	if err := r.Validate(); !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRelease)
	}
}

func TestRelease_Validate_Invalid_Digest(t *testing.T) {
	r := validRelease()
	r.Digest = "invalid-digest"
	if err := r.Validate(); !errors.Is(err, ErrInvalidDigest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidDigest)
	}
}

func TestRelease_Validate_Invalid_MissingDigest(t *testing.T) {
	r := validRelease()
	r.Digest = ""
	if err := r.Validate(); !errors.Is(err, ErrInvalidDigest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidDigest)
	}
}

func TestRelease_Validate_Invalid_Timestamps(t *testing.T) {
	r := validRelease()
	r.CreatedAt = 2
	err := r.Validate()
	if !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("expected ErrInvalidRelease, got %v", err)
	}
}

func TestReleaseList_Validate_Valid_Empty(t *testing.T) {
	l := ReleaseList{}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestReleaseList_Validate_Valid_NonEmpty(t *testing.T) {
	l := ReleaseList{
		Releases:   []Release{validRelease()},
		NextCursor: "abc",
	}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestReleaseList_Validate_Invalid_NestedRelease(t *testing.T) {
	r := validRelease()
	r.Version = "bad"
	l := ReleaseList{
		Releases: []Release{r},
	}
	err := l.Validate()
	if !errors.Is(err, ErrInvalidRelease) {
		t.Errorf("expected ErrInvalidRelease, got %v", err)
	}
}
