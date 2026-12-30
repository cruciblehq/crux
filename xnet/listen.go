package xnet

import (
	"net"
	"os"

	"github.com/cruciblehq/crux/crex"
)

// Description of errors from [ListenUnix].
const descListenUnix = "failed to listen on a Unix socket"

// Listens on a new Unix stream socket at path, with permission mode mode.
//
// The permissions of a socket's file decide who may connect to it, and a new
// socket takes them from the process's umask, so they are set here once it
// exists. path must not exist. The socket's file is removed when its mode
// cannot be set.
func ListenUnix(path string, mode os.FileMode) (*net.UnixListener, error) {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: path,
		Net:  "unix",
	})
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(descListenUnix).
			Reason("socket %s could not be created", path).
			Err()
	}
	if err := os.Chmod(path, mode); err != nil {
		// Closing a listener removes its socket's file.
		_ = listener.Close()
		return nil, crex.From(crex.Explain(err)).
			Description(descListenUnix).
			Reason("the permissions of socket %s could not be set", path).
			Err()
	}
	return listener, nil
}
