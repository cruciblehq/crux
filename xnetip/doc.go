// Package xnetip extends [net/netip] with address and prefix helpers.
//
// A program that hands out addresses of its own, such as one that gives
// containers addresses on a machine, needs a few operations that netip does
// not have. It needs a private network that is unlikely to clash with any
// other: [RandomUniqueLocal] gives a unique local IPv6 prefix with a random
// global ID, as RFC 4193 recommends. It needs to split that network at
// random: [RandomPrefix] gives a random prefix of a given length inside
// another, and [RandomAddr] a random address inside a prefix. And it needs to
// know whether a prefix it picked is already in use: [ContainsAny] tells
// whether a prefix holds any of a list of others.
//
// The functions follow netip's own convention for values that cannot be
// built: they return the zero value, which is not valid, rather than an error.
package xnetip
