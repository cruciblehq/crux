package main

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/compute"
)

func TestProviderForLocal(t *testing.T) {
	if _, err := providerFor(compute.Local); err != nil {
		t.Errorf("providerFor(local) = %v, want nil", err)
	}
}

func TestProviderForUnknown(t *testing.T) {
	if _, err := providerFor(compute.ProviderName("bogus")); !errors.Is(err, compute.ErrUnsupportedProvider) {
		t.Errorf("providerFor(bogus) = %v, want %v", err, compute.ErrUnsupportedProvider)
	}
}
