//go:build !linux

package netns

// Puts a network namespace's firewall back to the baseline. Only Linux has
// network namespaces, so this fails with [ErrUnsupportedPlatform].
func ResetFirewall() error {
	return unsupported()
}

// Rewrites a network namespace's firewall. Only Linux has network namespaces,
// so this fails with [ErrUnsupportedPlatform].
func WriteFirewall(_ []Endpoint) error {
	return unsupported()
}
