package containerd

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"

	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xos"
)

// Description of errors from opening a worker container's DNS server.
const descServeNames = "failed to serve a worker's names"

// Address and port of the DNS server in each worker container's network
// namespace ([withNamesServed]). Resolvers read only an address from
// resolv.conf, and ask DNS's own port, 53.
var dnsServerAddr = netip.AddrPortFrom(netip.IPv6Loopback(), 53)

// Name of the file in the agent's runtime directory that every worker
// container sees at [resolvConfPath].
const resolvConfName = "resolv.conf"

// Key of a line of the resolver's configuration that names a DNS server.
const resolvConfNameServer = "nameserver"

// Writes the resolver's configuration that worker containers see in
// runtimeDir, and returns its path.
//
// It names one DNS server, [dnsServerAddr] in the container's own network
// namespace. Every user may read it, since every process in a container may
// resolve names. Fails with [ErrBlueprint].
func writeResolvConf(runtimeDir string) (string, error) {
	path := filepath.Join(runtimeDir, resolvConfName)
	content := fmt.Sprintf("%s %s\n", resolvConfNameServer, dnsServerAddr.Addr())
	if err := os.WriteFile(path, []byte(content), xos.DefaultFileMode); err != nil {
		return "", crex.Wrapf(ErrBlueprint, crex.Explain(err), "file %s could not be written", path)
	}
	return path, nil
}

// Opens a DNS server's UDP and TCP sockets at address, in the network
// namespace at netnsPath, and returns them as files.
func openDNSSockets(netnsPath string, address netip.AddrPort) (*os.File, *os.File, error) {
	conn, err := netns.ListenUDP(netnsPath, address)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close()
	listener, err := netns.ListenTCP(netnsPath, address)
	if err != nil {
		return nil, nil, err
	}
	defer listener.Close()
	packet, err := conn.File()
	if err != nil {
		return nil, nil, crex.From(err).
			Description(descServeNames).
			Reason("the UDP socket could not be copied").
			Err()
	}
	stream, err := listener.File()
	if err != nil {
		_ = packet.Close()
		return nil, nil, crex.From(err).
			Description(descServeNames).
			Reason("the TCP socket could not be copied").
			Err()
	}
	return packet, stream, nil
}

// Returns the names that a worker of the service resolves, with the address
// of each.
//
// Each port of each dependency the service binds has a name for the address of
// its endpoint. A binding to a service that this instance does not run has no
// endpoints, so its ports have no names.
func (a *Agent) workerNames(b *blueprint, service string) control.Names {
	names := control.Names{
		Addresses: make(map[string]netip.Addr),
	}
	i := slices.IndexFunc(b.info.Services, func(s bundle.Service) bool {
		return s.ID == service
	})
	if i < 0 {
		return names
	}
	addrs := a.endpointAddrs(b)
	for local, binding := range b.info.Services[i].Bindings {
		for _, port := range binding.Ports {
			addr, ok := addrs[boundPort{
				service: binding.Service,
				name:    port,
			}]
			if ok {
				names.Addresses[companion.PortName(local, port)] = addr
			}
		}
	}
	return names
}
