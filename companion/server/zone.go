package server

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/crex"
)

// The names of a worker's blueprint that the worker resolves.
type zone struct {
	addrs map[string]netip.Addr // Address of each name, by its fully qualified name in lowercase.
	nodes map[string]bool       // Every name that exists, those with an address and every name above them in the domain.
}

// Returns the zone with the names in addrs.
//
// A name above one with an address exists too, with no address of its own,
// so a query for it is answered with no records rather than as a name that
// does not exist. Otherwise a resolver that asks for each part of a name in
// turn would conclude that nothing below it exists.
func newZone(addrs map[string]netip.Addr) zone {
	z := zone{
		addrs: addrs,
		nodes: make(map[string]bool),
	}
	for name := range addrs {
		for n := name; n != companion.NameDomain; n = n[strings.IndexByte(n, '.')+1:] {
			z.nodes[n] = true
		}
	}
	z.nodes[companion.NameDomain] = true
	return z
}

// Returns the response to the DNS message query, or nil when query is not a
// message to respond to.
//
// A message that does not parse, or is itself a response, gets no response,
// since nothing in it can be trusted to address one.
func (z zone) answer(ctx context.Context, query []byte) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(query)
	if err != nil || h.Response {
		return nil
	}
	q, rcode := onlyQuestion(&p, h)
	var addr netip.Addr
	if rcode == dnsmessage.RCodeSuccess {
		addr, rcode = z.resolve(q)
	}
	resp, err := response(h, q, rcode, addr)
	if err != nil {
		crex.LogError(ctx, crex.From(err).
			Description("failed to answer a worker's DNS query").
			Blame(crex.BlameDeveloper).
			Err())
		return nil
	}
	slog.DebugContext(ctx, "DNS query answered",
		"name", q.Name.String(),
		"type", q.Type.String(),
		"rcode", rcode.String(),
	)
	return resp
}

// Returns the only question of the message p parses, whose header is h, and
// the response code that says whether the message can be answered.
//
// The server answers standard queries with one question, which is all a
// resolver sends.
func onlyQuestion(p *dnsmessage.Parser, h dnsmessage.Header) (dnsmessage.Question, dnsmessage.RCode) {
	if h.OpCode != 0 {
		return dnsmessage.Question{}, dnsmessage.RCodeNotImplemented
	}
	q, err := p.Question()
	if err != nil {
		return dnsmessage.Question{}, dnsmessage.RCodeFormatError
	}
	if _, err := p.Question(); !errors.Is(err, dnsmessage.ErrSectionDone) {
		return q, dnsmessage.RCodeFormatError
	}
	return q, dnsmessage.RCodeSuccess
}

// Returns the address that answers question q, if any, and the response code.
//
// A name outside [companion.NameDomain], or of a class other than Internet, is
// refused. A name in it that does not exist gets an error saying so. A name
// that exists with an address answers queries for IPv6 addresses, or for
// every type, with it, and any other type with no records.
func (z zone) resolve(q dnsmessage.Question) (netip.Addr, dnsmessage.RCode) {
	name := strings.ToLower(q.Name.String())
	if q.Class != dnsmessage.ClassINET || !inNameDomain(name) {
		return netip.Addr{}, dnsmessage.RCodeRefused
	}
	if !z.nodes[name] {
		return netip.Addr{}, dnsmessage.RCodeNameError
	}
	addr, ok := z.addrs[name]
	if !ok || (q.Type != dnsmessage.TypeAAAA && q.Type != dnsmessage.TypeALL) {
		return netip.Addr{}, dnsmessage.RCodeSuccess
	}
	return addr, dnsmessage.RCodeSuccess
}

// Whether the fully qualified name in lowercase is [companion.NameDomain] or a
// name below it.
func inNameDomain(name string) bool {
	return name == companion.NameDomain || strings.HasSuffix(name, "."+companion.NameDomain)
}

// Returns the response to the query whose header is h and whose question is q,
// with rcode, and an answer of addr when it is valid.
//
// The response repeats the question as it was asked, letter case included,
// since resolvers check it. Names in [companion.NameDomain] are answered with
// authority. The server does no recursion, so it never says it can.
func response(h dnsmessage.Header, q dnsmessage.Question, rcode dnsmessage.RCode, addr netip.Addr) ([]byte, error) {
	b := dnsmessage.NewBuilder(make([]byte, 0, 512), dnsmessage.Header{
		ID:                 h.ID,
		Response:           true,
		OpCode:             h.OpCode,
		Authoritative:      rcode != dnsmessage.RCodeRefused && inNameDomain(strings.ToLower(q.Name.String())),
		RecursionDesired:   h.RecursionDesired,
		RCode:              rcode,
		RecursionAvailable: false,
	})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if q.Name.Length > 0 {
		if err := b.Question(q); err != nil {
			return nil, err
		}
	}
	if addr.IsValid() {
		if err := addAnswer(&b, q.Name, addr); err != nil {
			return nil, err
		}
	}
	return b.Finish()
}

// Adds to b the answer that name has the IPv6 address addr.
func addAnswer(b *dnsmessage.Builder, name dnsmessage.Name, addr netip.Addr) error {
	if err := b.StartAnswers(); err != nil {
		return err
	}
	return b.AAAAResource(dnsmessage.ResourceHeader{
		Name:  name,
		Class: dnsmessage.ClassINET,
		TTL:   nameTTL,
	}, dnsmessage.AAAAResource{AAAA: addr.As16()})
}
