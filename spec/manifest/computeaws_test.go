package manifest

import (
	"errors"
	"testing"
)

func TestComputeAWSValidate(t *testing.T) {
	c := ComputeAWS{InstanceType: "t3.micro"}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_ValidDedicated(t *testing.T) {
	c := ComputeAWS{InstanceType: "t3.micro", Tenancy: "dedicated"}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_ValidHost(t *testing.T) {
	c := ComputeAWS{InstanceType: "t3.micro", Tenancy: "host"}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_MissingInstanceType(t *testing.T) {
	c := ComputeAWS{}
	if err := c.Validate(); !errors.Is(err, ErrMissingComputeInstanceType) {
		t.Errorf("Validate() = %v, want %v", err, ErrMissingComputeInstanceType)
	}
}

func TestComputeAWSValidate_InvalidTenancy(t *testing.T) {
	c := ComputeAWS{InstanceType: "t3.micro", Tenancy: "weird"}
	if err := c.Validate(); !errors.Is(err, ErrInvalidTenancy) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidTenancy)
	}
}
