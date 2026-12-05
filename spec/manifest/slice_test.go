package manifest

import (
	"errors"
	"testing"
)

func validSlice() Slice {
	return Slice{
		Compute: "c1",
		Replicas: []Replica{
			{ID: "svc-7f3k", Service: "svc", Environment: "prod", Workers: []Worker{{Name: "main"}}},
		},
	}
}

func testServices() []Ref {
	return []Ref{
		{ID: "svc", Ref: "crucible/foo 1.0.0"},
	}
}

func testEnvironments() map[string]Environment {
	return map[string]Environment{
		"prod": {ID: "prod"},
	}
}

func TestValidateSlices(t *testing.T) {
	slices := map[string]Slice{"s1": validSlice()}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); err != nil {
		t.Errorf("ValidateSlices() = %v, want nil", err)
	}
}

func TestValidateSlices_IDNotALabel(t *testing.T) {
	other := validSlice()
	other.Replicas[0].ID = "svc-9a2b"
	slices := map[string]Slice{
		"s1":  validSlice(),
		"s/1": other,
	}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateSlices_NoCompute(t *testing.T) {
	slices := map[string]Slice{
		"s1": {Replicas: validSlice().Replicas},
	}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateSlices_NoReplicas(t *testing.T) {
	slices := map[string]Slice{
		"s1": {Compute: "c1"},
	}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateSlices_InvalidReplica(t *testing.T) {
	s := validSlice()
	s.Replicas[0].ID = ""
	slices := map[string]Slice{"s1": s}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateSlices_UnknownService(t *testing.T) {
	s := validSlice()
	s.Replicas[0].Service = "ghost"
	slices := map[string]Slice{"s1": s}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateSlices_UnknownEnvironment(t *testing.T) {
	s := validSlice()
	s.Replicas[0].Environment = "ghost"
	slices := map[string]Slice{"s1": s}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateSlices_SameReplicaIDTwice(t *testing.T) {
	slices := map[string]Slice{
		"s1": validSlice(),
		"s2": validSlice(),
	}
	if err := ValidateSlices(slices, testServices(), testEnvironments()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}
