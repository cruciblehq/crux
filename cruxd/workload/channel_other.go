//go:build !linux

package workload

import (
	"os"
	"runtime"

	"github.com/cruciblehq/crux/utils/crex"
)

// Returns the two ends of a new channel. Only Linux has Unix socket pairs that
// keep message boundaries, so this fails with [ErrUnsupportedPlatform].
func channelPair() (*channel, *channel, error) {
	return nil, nil, unsupported()
}

// Returns the end of a channel on f. Fails with [ErrUnsupportedPlatform], like
// [channelPair].
func inheritChannel(_ *os.File) (*channel, error) {
	return nil, unsupported()
}

// Receives the next message. Fails with [ErrUnsupportedPlatform], like
// [channelPair].
func (c *channel) receive() ([]byte, error) {
	return nil, unsupported()
}

// Returns the error of what this platform does not support.
func unsupported() error {
	return crex.Newf(ErrUnsupportedPlatform, "%s has no Unix socket pairs that keep message boundaries", crex.Safe(runtime.GOOS))
}
