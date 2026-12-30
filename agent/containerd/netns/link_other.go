//go:build !linux

package netns

import "net/netip"

// Joins a container's network namespace to the instance with a link. Fails
// with [ErrUnsupportedPlatform].
func (c *Conn) AddLinkToNamespace(_ string, _ []netip.Addr) (string, error) {
	return "", unsupported()
}
