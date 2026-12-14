package manifest

import "github.com/cruciblehq/crux/utils/crex"

// Local compute configuration.
//
// Compute that is a directly reachable host. Unlike cloud providers, no
// provisioning API is involved. The executor connects to the host as it is.
type ComputeLocal struct {
	Host string `codec:"host,omitempty"` // Hostname or IP address of the host.
}

// Validates the local compute configuration.
func (c *ComputeLocal) Validate() error {
	if c.Host == "" {
		return crex.Newf(ErrInvalidCompute, "the local compute has no host")
	}
	return nil
}
