package netinfo

import (
	"net/netip"
	"testing"
)

func TestExcludeIPv6PreservesExactCoverage(t *testing.T) {
	parent := netip.MustParsePrefix("2001:db8::/120")
	xs := []netip.Prefix{netip.MustParsePrefix("2001:db8::40/122"), netip.MustParsePrefix("2001:db8::1/128"), netip.MustParsePrefix("192.0.2.0/24")}
	parts := ExcludePrefixes(parent, xs)
	for i := 0; i < 256; i++ {
		b := parent.Addr().As16()
		b[15] = byte(i)
		a := netip.AddrFrom16(b)
		n := 0
		for _, p := range parts {
			if p.Contains(a) {
				n++
			}
			if !parent.Contains(p.Addr()) || p.Bits() < parent.Bits() {
				t.Fatal("expanded beyond parent")
			}
		}
		want := 1
		if i == 1 || i >= 64 && i < 128 {
			want = 0
		}
		if n != want {
			t.Fatalf("%s matches %d, want %d", a, n, want)
		}
	}
}
