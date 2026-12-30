package bundle

import (
	"errors"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/manifest"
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
	w := Worker{Name: strings.Repeat("a", manifest.MaxIDLength+1)}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWorker) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWorker)
	}
}

func TestWorkerValidate_UnknownProfile(t *testing.T) {
	w := Worker{
		Name:    "main",
		Profile: "privileged",
	}
	err := w.Validate()
	if !errors.Is(err, ErrInvalidWorker) || !errors.Is(err, ErrInvalidProfile) {
		t.Errorf("Validate() = %v, want %v from %v", err, ErrInvalidWorker, ErrInvalidProfile)
	}
}
