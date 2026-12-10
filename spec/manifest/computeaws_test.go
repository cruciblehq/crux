package manifest

import (
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestComputeAWSValidate(t *testing.T) {
	c := ComputeAWS{InstanceType: "t3.micro"}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_ValidDedicated(t *testing.T) {
	c := ComputeAWS{
		InstanceType: "t3.micro",
		Tenancy:      "dedicated",
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_ValidHost(t *testing.T) {
	c := ComputeAWS{
		InstanceType: "t3.micro",
		Tenancy:      "host",
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestComputeAWSValidate_MissingInstanceType(t *testing.T) {
	c := ComputeAWS{}
	if err := c.Validate(); crex.Reason(err) != "the AWS compute has no instance type" {
		t.Errorf("Validate() = %v, want an error for the missing instance type", err)
	}
}

func TestComputeAWSValidate_InvalidTenancy(t *testing.T) {
	c := ComputeAWS{
		InstanceType: "t3.micro",
		Tenancy:      "weird",
	}
	if err := c.Validate(); crex.Reason(err) != `EC2 tenancy "weird" is not one of default, dedicated, or host` {
		t.Errorf("Validate() = %v, want an error for the tenancy", err)
	}
}
