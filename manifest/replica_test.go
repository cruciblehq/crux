package manifest

import (
	"errors"
	"testing"
)

func TestReplicaValidate(t *testing.T) {
	r := Replica{
		ID:      "api-7f3k",
		Service: "api",
		Workers: []Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestReplicaValidate_NoID(t *testing.T) {
	r := Replica{
		Service: "api",
		Workers: []Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestReplicaValidate_IDNotALabel(t *testing.T) {
	r := Replica{
		ID:      "Api_1",
		Service: "api",
		Workers: []Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestReplicaValidate_NoService(t *testing.T) {
	r := Replica{
		ID: "api-7f3k",
		Workers: []Worker{
			{Name: "main"},
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestReplicaValidate_NoWorkers(t *testing.T) {
	r := Replica{
		ID:      "api-7f3k",
		Service: "api",
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplica)
	}
}

func TestReplicaValidate_InvalidWorker(t *testing.T) {
	r := Replica{
		ID:      "api-7f3k",
		Service: "api",
		Workers: []Worker{
			{Name: "Main"},
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidWorker) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorker)
	}
}

func TestReplicaValidate_DuplicateWorker(t *testing.T) {
	r := Replica{
		ID:      "api-7f3k",
		Service: "api",
		Workers: []Worker{
			{Name: "main"},
			{Name: "main"},
		},
	}
	if err := r.Validate(); !errors.Is(err, ErrInvalidReplica) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidReplica)
	}
}
