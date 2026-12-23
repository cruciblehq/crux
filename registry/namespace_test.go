package registry

import (
	"errors"
	"testing"
)

func validNamespace() Namespace {
	return Namespace{
		Name:      "my-namespace",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
}

func TestNamespaceInfo_Validate(t *testing.T) {
	info := NamespaceInfo{Description: "anything"}
	if err := info.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestNamespace_Validate_Valid(t *testing.T) {
	ns := Namespace{
		Name:      "my-namespace",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	if err := ns.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNamespace_Validate_Valid_WithResourceCount(t *testing.T) {
	ns := Namespace{
		Name:          "my-namespace",
		ResourceCount: 3,
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	if err := ns.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNamespace_Validate_Invalid_Name(t *testing.T) {
	ns := Namespace{
		Name:      "",
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	err := ns.Validate()
	if !errors.Is(err, ErrInvalidNamespace) {
		t.Errorf("expected ErrInvalidNamespace, got %v", err)
	}
}

func TestNamespace_Validate_Invalid_Timestamps(t *testing.T) {
	ns := Namespace{
		Name:      "my-namespace",
		CreatedAt: 2,
		UpdatedAt: 1,
	}
	err := ns.Validate()
	if !errors.Is(err, ErrInvalidNamespace) {
		t.Errorf("expected ErrInvalidNamespace, got %v", err)
	}
}

func TestNamespace_Validate_Invalid_NegativeResourceCount(t *testing.T) {
	ns := Namespace{
		Name:          "my-namespace",
		ResourceCount: -1,
		CreatedAt:     1,
		UpdatedAt:     1,
	}
	err := ns.Validate()
	if !errors.Is(err, ErrInvalidNamespace) {
		t.Errorf("expected ErrInvalidNamespace, got %v", err)
	}
}

func TestNamespaceList_Validate_Valid_Empty(t *testing.T) {
	l := NamespaceList{}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNamespaceList_Validate_Valid_NonEmpty(t *testing.T) {
	l := NamespaceList{
		Namespaces: []Namespace{
			{Name: "my-namespace", CreatedAt: 1, UpdatedAt: 1},
		},
		NextCursor: "abc",
	}
	if err := l.Validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNamespaceList_Validate_Invalid_NestedNamespace(t *testing.T) {
	l := NamespaceList{
		Namespaces: []Namespace{
			{Name: "", CreatedAt: 1, UpdatedAt: 1},
		},
	}
	err := l.Validate()
	if !errors.Is(err, ErrInvalidNamespace) {
		t.Errorf("expected ErrInvalidNamespace, got %v", err)
	}
}
