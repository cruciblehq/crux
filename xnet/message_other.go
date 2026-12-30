//go:build !linux

package xnet

import (
	"net"
	"os"
)

// Sends a message with descriptors attached. Fails with
// [ErrUnsupportedPlatform].
func SendFiles(_ *net.UnixConn, _ []byte, _ ...*os.File) error {
	return unsupported()
}

// Receives a message with descriptors attached. Fails with
// [ErrUnsupportedPlatform].
func ReceiveFiles(_ *net.UnixConn, _ int) ([]byte, []*os.File, error) {
	return nil, nil, unsupported()
}
