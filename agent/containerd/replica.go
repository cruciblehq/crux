package containerd

import (
	"net/netip"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/containerd/netns"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// One replica of a blueprint.
type replica struct {
	desc     bundle.Replica // Replica as the description gives it.
	slice    string         // ID of the slice the replica runs in.
	cgroup   string         // Cgroup path of the replica's slice, relative to the cgroup root.
	stations []*station     // Stations of the replica's workers, in the order the replica declares them.
}

// Returns the blueprint's replica desc, which runs in slice sliceID.
//
// Its workers use the variables of the replica's environment.
func (a *Agent) newReplica(b *blueprint, sliceID string, desc bundle.Replica) *replica {
	rp := &replica{
		desc:   desc,
		slice:  sliceID,
		cgroup: sliceCgroup(b.namespace, sliceID),
	}
	env := b.info.Envs[desc.Env].Vars
	for _, w := range desc.Workers {
		delays := a.restarts
		rp.stations = append(rp.stations, &station{
			desc: w,
			opts: agent.ExecOptions{
				Env: env,
			},
			cgroup: workerCgroup(rp.cgroup, desc.ID, w.Name),
			delays: &delays,
		})
	}
	return rp
}

// Returns the address connections to the replica should go to, and whether
// the replica is ready for them.
//
// A replica is ready when the current container of each of its workers has
// reported that it can serve. A replica of a service with ports has a single
// worker, which serves them, so its address is that worker's.
func (rp *replica) readyAddr() (netip.Addr, bool) {
	var addr netip.Addr
	for _, w := range rp.stations {
		n, ready := w.currentNetwork()
		if !ready || len(n.addrs) == 0 {
			return netip.Addr{}, false
		}
		addr = n.addrs[0]
	}
	return addr, addr.IsValid()
}

// Returns the containers the replica's workers run in now, as the firewall
// knows them, by link and addresses.
func (rp *replica) allClients() []netns.Client {
	var clients []netns.Client
	for _, w := range rp.stations {
		if n, _ := w.currentNetwork(); n.link != "" {
			clients = append(clients, netns.Client{
				Link:  n.link,
				Addrs: n.addrs,
			})
		}
	}
	return clients
}
