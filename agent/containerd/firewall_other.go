//go:build !linux

package containerd

import (
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Replaces the agent's table in the instance's firewall. Only Linux has the
// firewall the agent uses, so this fails with [ErrBlueprint].
func resetFirewall() error {
	return crex.Newf(ErrBlueprint, "%s has no nftables firewall", crex.Safe(runtime.GOOS))
}
