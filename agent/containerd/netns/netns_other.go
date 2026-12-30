//go:build !linux

package netns

import (
	"net"
	"net/netip"
	"runtime"

	"github.com/cruciblehq/crux/crex"
)

// Reason of every failure on this platform, with %s for its name.
const reasonNoNamespaces = "%s has no network namespaces"

// Resets the directory of network namespaces. Only Linux has network namespaces,
// so this fails with [ErrUnsupportedPlatform].
func ResetDir(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Creates a network namespace. Only Linux has network namespaces, so this fails
// with [ErrUnsupportedPlatform].
func Create(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Deletes a network namespace. Only Linux has network namespaces, so this fails
// with [ErrUnsupportedPlatform].
func Delete(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Brings loopback up in a network namespace. Only Linux has network namespaces,
// so this fails with [ErrUnsupportedPlatform].
func EnableLoopback(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Writes a network namespace's setting. Only Linux has network namespaces, so
// this fails with [ErrUnsupportedPlatform].
func WriteSysctl(_, _, _ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Turns on IPv6 forwarding. Only Linux has network namespaces, so this fails
// with [ErrUnsupportedPlatform].
func EnableForwarding() error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Turns off IPv6 forwarding. Only Linux has network namespaces, so this fails
// with [ErrUnsupportedPlatform].
func DisableForwarding() error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Deletes every network namespace in a directory. Only Linux has network
// namespaces, so this fails with [ErrUnsupportedPlatform].
func DeleteAll(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Opens a UDP socket in a network namespace. Only Linux has network
// namespaces, so this fails with [ErrUnsupportedPlatform].
func ListenUDP(_ string, _ netip.AddrPort) (*net.UDPConn, error) {
	return nil, crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}

// Opens a listening TCP socket in a network namespace. Only Linux has network
// namespaces, so this fails with [ErrUnsupportedPlatform].
func ListenTCP(_ string, _ netip.AddrPort) (*net.TCPListener, error) {
	return nil, crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}
