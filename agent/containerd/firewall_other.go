//go:build !linux

package containerd

import (
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Puts the instance's firewall back to the baseline. The agent's firewall
// exists only on Linux, so this always fails with [ErrBlueprint].
func resetFirewall() error {
	return writeFirewall(nil)
}

// Rewrites the instance's firewall. The agent's firewall exists only on
// Linux, so this always fails with [ErrBlueprint].
func writeFirewall(_ []endpointRule) error {
	return crex.Newf(ErrBlueprint, "%s has no nftables firewall", crex.Safe(runtime.GOOS))
}
