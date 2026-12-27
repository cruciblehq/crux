//go:build linux

package containerd

import (
	"github.com/google/nftables"
	"github.com/google/nftables/expr"

	"github.com/cruciblehq/crux/crex"
)

// Name of the agent's nftables table on the instance.
const firewallTable = "cruxd"

// Register the rules load each value into before comparing it.
const firewallRegister = 1

// Replaces the agent's table in the instance's firewall with the baseline,
// which allows no traffic to or from a container.
//
// The table lives in the instance's network namespace and holds a chain on
// each of the input, forward, and output hooks. Each chain accepts what no
// rule of it drops, so the instance's own traffic is untouched. Every packet
// that enters or leaves the instance through a container's link is dropped.
// The table is replaced in one transaction, so no packet ever sees a table
// that is half built, and the table outlives the agent, so containers stay
// closed while it restarts. Fails with [ErrBlueprint].
func resetFirewall() error {
	c, err := nftables.New()
	if err != nil {
		return firewallError(err)
	}
	return applyBaselineFirewall(c)
}

// Replaces the agent's table on c with the baseline ([resetFirewall]).
//
// Fails with [ErrBlueprint].
func applyBaselineFirewall(c *nftables.Conn) error {
	table := &nftables.Table{
		Family: nftables.TableFamilyINet,
		Name:   firewallTable,
	}
	// Adding the table first lets the deletion succeed when it does not exist.
	c.AddTable(table)
	c.DelTable(table)
	c.AddTable(table)
	addDropChain(c, table, "input", nftables.ChainHookInput, expr.MetaKeyIIFNAME)
	addDropChain(c, table, "output", nftables.ChainHookOutput, expr.MetaKeyOIFNAME)
	addDropChain(c, table, "forward", nftables.ChainHookForward, expr.MetaKeyIIFNAME, expr.MetaKeyOIFNAME)
	if err := c.Flush(); err != nil {
		return firewallError(err)
	}
	return nil
}

// Adds to table a chain named name on hook, that drops every packet on the
// containers' links.
//
// Each of keys selects a link the packet enters or leaves through, and gets
// a rule of its own.
func addDropChain(c *nftables.Conn, table *nftables.Table, name string, hook *nftables.ChainHook, keys ...expr.MetaKey) {
	chain := addChain(c, table, name, hook)
	for _, key := range keys {
		addRule(c, chain, linkMatch(key), verdict(expr.VerdictDrop))
	}
}

// Adds to table a filter chain named name on hook, which accepts what its
// rules do not drop.
func addChain(c *nftables.Conn, table *nftables.Table, name string, hook *nftables.ChainHook) *nftables.Chain {
	accept := nftables.ChainPolicyAccept
	return c.AddChain(&nftables.Chain{
		Name:     name,
		Table:    table,
		Type:     nftables.ChainTypeFilter,
		Hooknum:  hook,
		Priority: nftables.ChainPriorityFilter,
		Policy:   &accept,
	})
}

// Adds to chain a rule made of parts, in order.
func addRule(c *nftables.Conn, chain *nftables.Chain, parts ...[]expr.Any) {
	var exprs []expr.Any
	for _, p := range parts {
		exprs = append(exprs, p...)
	}
	c.AddRule(&nftables.Rule{
		Table: chain.Table,
		Chain: chain,
		Exprs: exprs,
	})
}

// Returns expressions that match a packet whose link, selected by key, is a
// container's link, by the name every such link starts with
// ([linkNamePrefix]).
func linkMatch(key expr.MetaKey) []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: key, Register: firewallRegister},
		&expr.Cmp{Op: expr.CmpOpEq, Register: firewallRegister, Data: []byte(linkNamePrefix)},
	}
}

// Returns the expression of verdict v.
func verdict(v expr.VerdictKind) []expr.Any {
	return []expr.Any{&expr.Verdict{Kind: v}}
}

// Returns err, a failure to change the instance's firewall.
func firewallError(err error) error {
	return crex.From(crex.Explain(err)).
		Is(ErrBlueprint).
		Description("cannot reset the instance's firewall").
		Reason("the table %s could not be replaced", firewallTable).
		Err()
}
