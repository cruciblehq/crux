package registry

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/reference"
)

func validResource() Resource {
	return Resource{
		Namespace: "my-namespace",
		Name:      "my-resource",
		Type:      "widget",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
}

func TestResourceInfo_Validate_Valid(t *testing.T) {
	info := ResourceInfo{Type: "widget"}
	if err := info.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResourceInfo_Validate_Invalid_Type(t *testing.T) {
	info := ResourceInfo{Type: ""}
	err := info.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResourceInfo_Validate_Invalid_TypeNotLowercaseLetters(t *testing.T) {
	info := ResourceInfo{Type: "Widget"}
	if err := info.Validate(); !errors.Is(err, reference.ErrInvalidType) {
		t.Errorf("Validate() = %v, want %v", err, reference.ErrInvalidType)
	}
}

func TestResource_Validate_Valid_WithLatestVersion(t *testing.T) {
	latest := "1.0.0"
	r := Resource{
		Namespace:     "my-namespace",
		Name:          "my-resource",
		Type:          "widget",
		LatestVersion: &latest,
		ReleaseCount:  1,
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	if err := r.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResource_Validate_Invalid_LatestVersion(t *testing.T) {
	latest := "not-a-version"
	r := Resource{
		Namespace:     "my-namespace",
		Name:          "my-resource",
		Type:          "widget",
		LatestVersion: &latest,
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResource_Validate_Invalid_NegativeReleaseCount(t *testing.T) {
	r := Resource{
		Namespace:    "my-namespace",
		Name:         "my-resource",
		Type:         "widget",
		ReleaseCount: -1,
		CreatedAt:    1,
		UpdatedAt:    1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResource_Validate_Valid(t *testing.T) {
	r := Resource{
		Namespace: "my-namespace",
		Name:      "my-resource",
		Type:      "widget",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	if err := r.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResource_Validate_Invalid_Namespace(t *testing.T) {
	r := Resource{
		Namespace: "",
		Name:      "my-resource",
		Type:      "widget",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResource_Validate_Invalid_Name(t *testing.T) {
	r := Resource{
		Namespace: "my-namespace",
		Name:      "",
		Type:      "widget",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResource_Validate_Invalid_Type(t *testing.T) {
	r := Resource{
		Namespace: "my-namespace",
		Name:      "my-resource",
		Type:      "",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResource_Validate_Invalid_Timestamps(t *testing.T) {
	r := Resource{
		Namespace: "my-namespace",
		Name:      "my-resource",
		Type:      "widget",
		CreatedAt: 2,
		UpdatedAt: 1,
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}

func TestResourceList_Validate_Valid_Empty(t *testing.T) {
	l := ResourceList{}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResourceList_Validate_Valid_NonEmpty(t *testing.T) {
	l := ResourceList{
		Resources: []Resource{
			{Namespace: "my-namespace", Name: "my-resource", Type: "widget", CreatedAt: 1, UpdatedAt: 1},
		},
		NextCursor: "abc",
	}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResourceList_Validate_Invalid_NestedResource(t *testing.T) {
	l := ResourceList{
		Resources: []Resource{
			{Namespace: "my-namespace", Name: "", Type: "widget", CreatedAt: 1, UpdatedAt: 1},
		},
	}
	err := l.Validate()
	if !errors.Is(err, ErrInvalidResource) {
		t.Errorf("expected ErrInvalidResource, got %v", err)
	}
}
