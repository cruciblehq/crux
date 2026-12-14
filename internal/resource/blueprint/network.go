package blueprint

import "github.com/cruciblehq/crux/spec/manifest"

// Derives the network entries of the infrastructure from the network specs of
// the containers.
//
// The network specs of the containers of every worker placed on a compute are
// merged into a single entry written to Infrastructure.Networks, keyed by
// compute ID. Ingress and egress rules are merged without duplicates. Compute
// whose containers declare no network still receives an empty entry, which
// denies all traffic at the perimeter.
func deriveNetworks(p *manifest.Plan) {
	nets := make(map[string]*manifest.Network, len(p.Infrastructure.Compute))

	for _, s := range p.Slices {
		net, ok := nets[s.Compute]
		if !ok {
			net = &manifest.Network{}
			nets[s.Compute] = net
		}
		for _, r := range s.Replicas {
			for _, w := range r.Workers {
				mergeNetwork(net, w.Spec.Network)
			}
		}
	}

	if p.Infrastructure.Networks == nil {
		p.Infrastructure.Networks = make(map[string]manifest.Network, len(nets))
	}
	for id, net := range nets {
		p.Infrastructure.Networks[id] = *net
	}
}

// Merges the network rules of a container into net.
func mergeNetwork(net *manifest.Network, from manifest.Network) {
	for _, rule := range from.Ingress {
		mergeIngress(net, manifest.IngressRule{
			Protocol: rule.Protocol,
			Port:     rule.Port,
		})
	}
	for _, rule := range from.Egress {
		mergeEgress(net, manifest.EgressRule{
			Protocol:    rule.Protocol,
			Port:        rule.Port,
			Destination: rule.Destination,
		})
	}
}

// Appends rule to net.Ingress unless an identical rule is already present.
func mergeIngress(net *manifest.Network, rule manifest.IngressRule) {
	for _, r := range net.Ingress {
		if r.Protocol == rule.Protocol && r.Port == rule.Port && r.Source == rule.Source {
			return
		}
	}
	net.Ingress = append(net.Ingress, rule)
}

// Appends rule to net.Egress unless an identical rule is already present.
func mergeEgress(net *manifest.Network, rule manifest.EgressRule) {
	for _, r := range net.Egress {
		if r.Protocol == rule.Protocol && r.Port == rule.Port && r.Destination == rule.Destination {
			return
		}
	}
	net.Egress = append(net.Egress, rule)
}
