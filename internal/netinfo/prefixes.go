package netinfo

import "net/netip"

// ExcludePrefixes subtracts contained networks without enumerating addresses.
// Disjoint and other-family prefixes leave the network unchanged.
func ExcludePrefixes(p netip.Prefix, exclusions []netip.Prefix) []netip.Prefix {
	parts := []netip.Prefix{p.Masked()}
	for _, x := range exclusions {
		var next []netip.Prefix
		for _, part := range parts {
			next = append(next, excludePrefix(part, x.Masked())...)
		}
		parts = next
	}
	return parts
}
func excludePrefix(p, x netip.Prefix) []netip.Prefix {
	if !p.Overlaps(x) {
		return []netip.Prefix{p}
	}
	if x.Bits() <= p.Bits() {
		return nil
	}
	n := p.Bits()
	addr := p.Addr()
	var right netip.Addr
	if addr.Is4() {
		b := addr.As4()
		b[n/8] |= 1 << (7 - n%8)
		right = netip.AddrFrom4(b)
	} else {
		b := addr.As16()
		b[n/8] |= 1 << (7 - n%8)
		right = netip.AddrFrom16(b)
	}
	a := excludePrefix(netip.PrefixFrom(addr, n+1), x)
	return append(a, excludePrefix(netip.PrefixFrom(right, n+1), x)...)
}
