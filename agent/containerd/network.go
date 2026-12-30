package containerd

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/netip"
	"path/filepath"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xnetip"
)

// The agent's runtime directory that holds each container's network namespace.
const netnsDirName = "netns"

// A container's network.
//
// Every container gets a network namespace of its own, which holds nothing
// until a relaxation joins it to the instance by a link ([withLinkToInstance]).
// The instance's firewall drops everything on the link except the connections
// a relaxation lets through ([Agent.allowBoundConnections]), so a container
// can reach only the services its own service is bound to.
type network struct {
	netns string       // The network namespace's path; empty before the namespace is created.
	link  string       // Name of the instance's end of the pair; empty before the namespace is joined to the instance.
	addrs []netip.Addr // The container's addresses, one for each address family it has.
}

// Prepares the instance for its containers' networks.
//
// The instance goes back to its baseline. The firewall drops everything
// ([netns.ResetFirewall]), and IPv6 forwarding is off until a container holds
// [Agent.forwarding]. The directory of network namespaces in runtimeDir is
// reset, and the instance gets its network prefix ([newInstancePrefix]), with
// one /64 of it set aside for endpoints' addresses. Returns the directory, a
// connection to the instance's routing netlink, the prefix, and the /64 for
// endpoints. Fails with [ErrBlueprint].
func openNetworking(runtimeDir string) (string, *netns.Conn, netip.Prefix, netip.Prefix, error) {
	if err := netns.ResetFirewall(); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	if err := netns.DisableForwarding(); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	netnsDir := filepath.Join(runtimeDir, netnsDirName)
	if err := netns.ResetDir(netnsDir); err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	links, err := netns.DialCurrent()
	if err != nil {
		return "", nil, netip.Prefix{}, netip.Prefix{}, crex.Wrap(ErrBlueprint, err)
	}
	prefix, err := newInstancePrefix(links)
	if err != nil {
		_ = links.Close()
		return "", nil, netip.Prefix{}, netip.Prefix{}, err
	}
	return netnsDir, links, prefix, xnetip.RandomPrefix(prefix, subnetBits), nil
}

// Creates a container's network with nothing in it: a network namespace that
// holds only loopback, which is down.
//
// The network namespace gets a random name, so no container ever finds another's.
func (a *Agent) createNetwork(ctx context.Context) (network, error) {
	n := network{
		netns: filepath.Join(a.netnsDir, rand.Text()),
	}
	if err := netns.Create(n.netns); err != nil {
		return network{}, err
	}
	slog.DebugContext(ctx, "network created", "namespace", n.netns)
	return n, nil
}

// Deletes the network's link, with its routes, if it has one, through links,
// the instance's routing netlink, and deletes its network namespace, if it has
// one.
func (n network) delete(ctx context.Context, links *netns.Conn) error {
	if n.netns == "" {
		return nil
	}
	var err error
	if n.link != "" {
		err = links.DeleteLink(n.link)
	}
	err = errors.Join(err, netns.Delete(n.netns))
	if err == nil {
		slog.DebugContext(ctx, "network deleted", "namespace", n.netns)
	}
	return err
}
