package containerd

import (
	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/oci"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/xnetip"
)

// A named set of relaxations, which a container gets on top of its baseline.
//
// A container gets exactly one profile, and nothing is allowed beyond the
// baseline that its profile does not hold. The baseline and the profile are
// the only things that decide what a container may do, so changing a profile
// changes everything its containers are allowed. A profile compiles the
// relaxations of one container, which runs the image for the worker at
// placement pl, if it has one. It changes nothing itself: the agent applies
// what it returns before the container starts ([Agent.relax]), so a profile
// that cannot relax a container fails before anything changes. A profile that
// acts on a worker, such as giving it its socket, fails for a container that
// no worker runs in ([placement.checkWorker]).
type profile func(a *Agent, img containerd.Image, pl placement) (relaxations, error)

// The profiles defined by the agent, by the name crux gives them.
//
// Every container gets its profile from here, by the name it was created with:
// a container a client creates, by the profile the client names, and a worker's
// container, by the profile the blueprint's plan names for the worker.
var profiles = map[bundle.Profile]profile{
	bundle.ProfileNone:   profileNone,
	bundle.ProfileBuild:  profileBuild,
	bundle.ProfileWorker: profileWorker,
}

// The profile that holds no relaxation, so the container keeps its baseline
// and cannot even start.
func profileNone(_ *Agent, _ containerd.Image, _ placement) (relaxations, error) {
	return relaxations{}, nil
}

// The profile for a build container.
//
// Recipe steps install packages and change files as root or as the user they
// name, so the container also gets the user each request names, the instance's
// network, the capabilities a build uses, the system filesystems below /dev,
// and a root filesystem it can write to.
func profileBuild(_ *Agent, img containerd.Image, _ placement) (relaxations, error) {
	spec := func(opts agent.ExecOptions) oci.SpecOpts {
		return oci.Compose(
			withSeccompAllowingOrdinaryCalls(),
			withMaskedProc(),
			withImageUser(img),
			withRequestedUser(opts),
			withReadableNewFiles(),
			withoutQuotaRlimits(),
			withoutCgroupQuotas(),
			withInstanceNetwork(),
			withCapabilities(buildCapabilities),
			withSystemMounts(buildMounts),
			withWritableRoot(),
		)
	}
	return relaxations{
		spec: spec,
	}, nil
}

// The profile of a worker's container.
//
// The container gets what every container needs to run, the worker's socket,
// and the resolver's configuration. Its network namespace is joined to the
// instance at an address in the blueprint's subnet, with loopback up and every
// port open to its processes, and the worker's companion answers the names of
// the worker's dependencies' ports in it. The instance forwards packets
// between containers, and its firewall lets the container reach the services
// its service is bound to.
func profileWorker(a *Agent, img containerd.Image, pl placement) (relaxations, error) {
	if err := pl.checkWorker(); err != nil {
		return relaxations{}, err
	}
	spec := func(agent.ExecOptions) oci.SpecOpts {
		return oci.Compose(
			withSeccompAllowingOrdinaryCalls(),
			withMaskedProc(),
			withImageUser(img),
			withReadableNewFiles(),
			withoutQuotaRlimits(),
			withoutCgroupQuotas(),
			withWorkerSocket(pl.w),
			a.withWorkerResolvConf(),
		)
	}
	return relaxations{
		spec: spec,
		network: []networkOpt{
			withLinkToInstance(xnetip.RandomAddr(pl.b.subnet)),
			withLoopbackUp(),
			withEveryPortOpen(),
			withNamesServed(pl.w.socket, a.workerNames(pl.b, pl.rp.desc.Service)),
		},
		concessions: []*concession{a.forwarding, a.boundConnections},
	}, nil
}
