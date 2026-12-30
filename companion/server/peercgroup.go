package server

import (
	"context"
	"net"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/crex"
)

// The context key under which a connection's requests carry the peer's cgroup.
//
// A context finds a value by comparing keys, and keys of different types are
// never equal. A type of its own, which no other package can name, keeps any
// other code from reading or replacing the value. The key carries nothing
// itself, so it is an empty struct, which takes no memory.
type peerCgroupKey struct{}

// The cgroup a connection's peer is in, as the kernel reports it.
type peerCgroup struct {
	path string // Cgroup v2 path of the process that opened the connection.
	err  error  // Why the cgroup could not be read; nil when path is set.
}

// Adds the cgroup of the process that opened c to ctx, for the requests on c.
//
// The kernel records the process when the connection is opened, so it is
// read once for each connection.
func withPeerCgroup(ctx context.Context, c net.Conn) context.Context {
	conn, ok := c.(*net.UnixConn)
	if !ok {
		return context.WithValue(ctx, peerCgroupKey{}, peerCgroup{
			err: crex.Newf(cgroup.ErrPeerNotFound, "the connection is not a Unix socket connection"),
		})
	}
	path, err := cgroup.Peer(conn)
	return context.WithValue(ctx, peerCgroupKey{}, peerCgroup{
		path: path,
		err:  err,
	})
}

// Returns the peer's cgroup that [withPeerCgroup] added to ctx, or an empty
// one, with no path and no error, when ctx is not a connection's.
func peerCgroupOf(ctx context.Context) peerCgroup {
	p, _ := ctx.Value(peerCgroupKey{}).(peerCgroup)
	return p
}
