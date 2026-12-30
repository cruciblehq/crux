package agent

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest/bundle"
)

func TestContainerValidate(t *testing.T) {
	if err := (Container{ID: "c1"}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestContainerValidateNoID(t *testing.T) {
	if err := (Container{}).Validate(); !errors.Is(err, ErrInvalidContainer) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainer)
	}
}

func TestContainerInfoValidate(t *testing.T) {
	c := ContainerInfo{
		Image:   "sha256:aaa",
		Profile: bundle.ProfileBuild,
		Options: ExecOptions{
			Workdir: "/app",
		},
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestContainerInfoValidateNoImage(t *testing.T) {
	if err := (ContainerInfo{}).Validate(); !errors.Is(err, ErrInvalidContainerInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainerInfo)
	}
}

func TestContainerInfoValidateBadProfile(t *testing.T) {
	c := ContainerInfo{
		Image:   "sha256:aaa",
		Profile: "privileged",
	}
	err := c.Validate()
	if !errors.Is(err, ErrInvalidContainerInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainerInfo)
	}
	if !errors.Is(err, bundle.ErrInvalidProfile) {
		t.Errorf("Validate() = %v, want %v", err, bundle.ErrInvalidProfile)
	}
}

func TestContainerInfoValidateBadOptions(t *testing.T) {
	c := ContainerInfo{
		Image: "sha256:aaa",
		Options: ExecOptions{
			User: "root",
		},
	}
	err := c.Validate()
	if !errors.Is(err, ErrInvalidContainerInfo) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidContainerInfo)
	}
	if !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}
