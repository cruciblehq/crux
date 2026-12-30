package xnetip

import (
	"crypto/rand"
	"net/netip"
	"slices"
)

// Length of a unique local prefix with a random global ID (RFC 4193).
const uniqueLocalBits = 48

// First byte of every unique local address whose global ID is random.
const uniqueLocalByte = 0xfd

// Returns a unique local IPv6 /48 with a random global ID (RFC 4193).
//
// The 40 random bits make it unlikely that two networks that later meet use
// the same prefix.
func RandomUniqueLocal() netip.Prefix {
	var b [16]byte
	b[0] = uniqueLocalByte
	return RandomPrefix(netip.PrefixFrom(netip.AddrFrom16(b), 8), uniqueLocalBits)
}

// Returns a random prefix of length bits inside parent.
//
// The bits after parent's prefix and up to bits are random. Returns the zero
// Prefix when parent is not valid, or bits is shorter than parent's prefix or
// longer than its address, as [netip.PrefixFrom] does for bits out of range.
func RandomPrefix(parent netip.Prefix, bits int) netip.Prefix {
	if !parent.IsValid() || bits < parent.Bits() || bits > parent.Addr().BitLen() {
		return netip.Prefix{}
	}
	return netip.PrefixFrom(randomBits(parent.Masked().Addr(), parent.Bits(), bits), bits)
}

// Returns a random address inside p.
//
// Every bit after p's prefix is random. Returns the zero Addr when p is not
// valid.
func RandomAddr(p netip.Prefix) netip.Addr {
	if !p.IsValid() {
		return netip.Addr{}
	}
	return randomBits(p.Masked().Addr(), p.Bits(), p.Addr().BitLen())
}

// Whether p contains any of prefixes that is as long as p or longer.
//
// A shorter prefix that holds p, such as a default route, takes nothing away
// from p, so it does not count. A prefix of the other address family never
// counts.
func ContainsAny(p netip.Prefix, prefixes []netip.Prefix) bool {
	return slices.ContainsFunc(prefixes, func(q netip.Prefix) bool {
		return q.Bits() >= p.Bits() && p.Contains(q.Addr())
	})
}

// Returns addr with its bits from from up to to, counting from the most
// significant, set at random.
func randomBits(addr netip.Addr, from, to int) netip.Addr {
	b := addr.AsSlice()
	random := make([]byte, len(b))
	_, _ = rand.Read(random)
	for i := from; i < to; i++ {
		mask := byte(0x80) >> (i % 8)
		b[i/8] = b[i/8]&^mask | random[i/8]&mask
	}
	out, _ := netip.AddrFromSlice(b)
	return out
}
