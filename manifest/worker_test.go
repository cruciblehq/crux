package manifest

import (
	"errors"
	"strings"
	"testing"
)

func TestWorkerValidate(t *testing.T) {
	w := Worker{Name: "main"}
	if err := w.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestWorkerValidate_NoName(t *testing.T) {
	w := Worker{}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorker) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorker)
	}
}

func TestWorkerValidate_UppercaseName(t *testing.T) {
	w := Worker{Name: "Main"}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorker) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorker)
	}
}

func TestWorkerValidate_LongName(t *testing.T) {
	w := Worker{Name: strings.Repeat("a", maxIDLength+1)}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorker) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorker)
	}
}

func TestWorkerValidate_InvalidSpec(t *testing.T) {
	w := Worker{
		Name: "main",
		Spec: ContainerSpec{
			Network: Network{
				Ingress: []IngressRule{
					{Protocol: "nope"},
				},
			},
		},
	}
	if err := w.Validate(); !errors.Is(err, ErrInvalidContainerSpec) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainerSpec)
	}
}
