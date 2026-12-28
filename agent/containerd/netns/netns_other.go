//go:build !linux

package netns

import (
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

// Removes a network namespace. Only Linux has network namespaces, so this fails
// with [ErrUnsupportedPlatform].
func Remove(_ string) error {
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

// Removes every network namespace in a directory. Only Linux has network
// namespaces, so this fails with [ErrUnsupportedPlatform].
func RemoveAll(_ string) error {
	return crex.Newf(ErrUnsupportedPlatform, reasonNoNamespaces, crex.Safe(runtime.GOOS))
}
