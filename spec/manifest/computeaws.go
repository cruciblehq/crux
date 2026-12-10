package manifest

import "github.com/cruciblehq/crux/utils/crex"

// AWS EC2 compute configuration.
//
// Compute with AWS as the provider: an EC2 instance with the specified
// configuration, which the executor provisions.
type ComputeAWS struct {

	// EC2 instance type (e.g. "t3.micro").
	//
	// The instance type determines the hardware resources allocated. A list
	// of available instance types can be found in the AWS documentation:
	// https://aws.amazon.com/ec2/instance-types/.
	InstanceType string `codec:"instance_type"`

	// AWS region (e.g. "us-east-1").
	//
	// The region determines the geographic location of the compute. A
	// list of available regions can be found in the AWS documentation:
	// https://aws.amazon.com/about-aws/global-infrastructure/regions_az/.
	Region string `codec:"region,omitempty"`

	// Availability zone within the region (e.g. "us-east-1a").
	//
	// The availability zone determines the specific data center where the
	// compute is provisioned. If not specified, the executor may choose
	// any availability zone within the specified region. A list of available
	// availability zones can be found in the AWS documentation:
	// https://aws.amazon.com/about-aws/global-infrastructure/regions_az/.
	AvailabilityZone string `codec:"availability_zone,omitempty"`

	// Hardware tenancy of the instance.
	//
	// One of "default" (shared hardware), "dedicated" (single-tenant hardware),
	// or "host" (dedicated physical host). Empty means "default".
	Tenancy string `codec:"tenancy,omitempty"`
}

// Validates the instance type and tenancy.
func (c *ComputeAWS) Validate() error {
	if c.InstanceType == "" {
		return crex.Newf(ErrInvalidCompute, "the AWS compute has no instance type")
	}
	switch c.Tenancy {
	case "", "default", "dedicated", "host":
		return nil
	default:
		return crex.Newf(ErrInvalidCompute, "EC2 tenancy %q is not one of default, dedicated, or host", c.Tenancy)
	}
}
