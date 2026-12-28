package bundle

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func validSlice() Slice {
	return Slice{
		Compute: "c1",
		Replicas: []Replica{
			{ID: "svc-7f3k", Service: "svc", Env: "prod", Workers: []Worker{{Name: "main"}}},
		},
	}
}

func testServices() []Service {
	return []Service{
		{ID: "svc", Ref: "crucible/foo 1.0.0 sha256:abc"},
	}
}

func testEnvs() map[string]manifest.Env {
	return map[string]manifest.Env{
		"prod": {ID: "prod"},
	}
}

func TestValidateAllSlices(t *testing.T) {
	slices := map[string]Slice{"s1": validSlice()}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); err != nil {
		t.Errorf("ValidateAllSlices() = %v, want nil", err)
	}
}

func TestValidateAllSlices_IDNotALabel(t *testing.T) {
	other := validSlice()
	other.Replicas[0].ID = "svc-9a2b"
	slices := map[string]Slice{
		"s1":  validSlice(),
		"s/1": other,
	}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateAllSlices_NoCompute(t *testing.T) {
	slices := map[string]Slice{
		"s1": {Replicas: validSlice().Replicas},
	}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateAllSlices_NoReplicas(t *testing.T) {
	slices := map[string]Slice{
		"s1": {Compute: "c1"},
	}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}

func TestValidateAllSlices_InvalidReplica(t *testing.T) {
	s := validSlice()
	s.Replicas[0].ID = ""
	slices := map[string]Slice{"s1": s}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateAllSlices_UnknownService(t *testing.T) {
	s := validSlice()
	s.Replicas[0].Service = "ghost"
	slices := map[string]Slice{"s1": s}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateAllSlices_UnknownEnv(t *testing.T) {
	s := validSlice()
	s.Replicas[0].Env = "ghost"
	slices := map[string]Slice{"s1": s}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateAllSlices_PortsWithSeveralWorkers(t *testing.T) {
	s := validSlice()
	s.Replicas[0].Workers = []Worker{{Name: "main"}, {Name: "aux"}}
	services := testServices()
	services[0].Ingress = manifest.Ingress{"http": {Number: 80, Protocol: manifest.ProtocolTCP}}
	if err := ValidateAllSlices(map[string]Slice{"slice-1": s}, services, testEnvs()); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestValidateAllSlices_SameReplicaIDTwice(t *testing.T) {
	slices := map[string]Slice{
		"s1": validSlice(),
		"s2": validSlice(),
	}
	if err := ValidateAllSlices(slices, testServices(), testEnvs()); !errors.Is(err, ErrInvalidSlice) {
		t.Errorf("ValidateAllSlices() = %v, want %v", err, ErrInvalidSlice)
	}
}
