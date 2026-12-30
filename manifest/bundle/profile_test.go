package bundle

import (
	"errors"
	"testing"
)

func TestProfileValidate(t *testing.T) {
	for _, p := range []Profile{ProfileNone, ProfileBuild, ProfileWorker} {
		if err := p.Validate(); err != nil {
			t.Errorf("Profile(%q).Validate() = %v, want nil", p, err)
		}
	}
}

func TestProfileValidateUnknown(t *testing.T) {
	if err := Profile("privileged").Validate(); !errors.Is(err, ErrInvalidProfile) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidProfile)
	}
}
