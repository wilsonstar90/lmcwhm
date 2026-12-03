package site

import (
	"errors"
	"net/netip"
	"strings"
	"unicode/utf8"
)

var ErrBadStopIPs = errors.New("site.invalid_stop_ips")
var ErrBadStopHTML = errors.New("site.invalid_stop_html")
var ErrStopUnsupported = errors.New("site.stop_exceptions_unsupported")

// applyStopSettings accepts only literal addresses/prefixes; no header or hostname is trusted here.
func applyStopSettings(s *Site, in UpdateInput) error {
	if in.StopAllowIPs != nil {
		if len(*in.StopAllowIPs) > 256 {
			return ErrBadStopIPs
		}
		out := []string{}
		seen := map[string]bool{}
		for _, value := range *in.StopAllowIPs {
			value = strings.TrimSpace(value)
			p, err := netip.ParsePrefix(value)
			if err != nil {
				a, e := netip.ParseAddr(value)
				if e != nil || a.Zone() != "" {
					return ErrBadStopIPs
				}
				a = a.Unmap()
				p = netip.PrefixFrom(a, a.BitLen())
			}
			if p.Addr().Is4In6() {
				if p.Bits() < 96 {
					return ErrBadStopIPs
				}
				p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
			}
			p = p.Masked()
			if p.Bits() == 0 || p.Addr().IsUnspecified() || p.Addr().IsMulticast() {
				return ErrBadStopIPs
			}
			value = p.String()
			if p.IsSingleIP() {
				value = p.Addr().String()
			}
			if !seen[value] {
				out = append(out, value)
				seen[value] = true
			}
		}
		s.StopAllowIPs = out
	}
	if in.StopHTML != nil {
		html := strings.TrimSpace(*in.StopHTML)
		if len(html) > 64<<10 || !utf8.ValidString(html) || strings.ContainsRune(html, 0) {
			return ErrBadStopHTML
		}
		s.StopHTML = html
	}
	mode := s.StopMode
	if in.StopMode != nil {
		mode = *in.StopMode
	}
	if mode == "custom" && s.StopHTML == "" {
		return ErrBadStopHTML
	}
	if (s.Passthrough || s.target() == TargetPassthrough) && (len(s.StopAllowIPs) > 0 || mode == "custom") {
		return ErrStopUnsupported
	}
	return nil
}

func projectStopped(s Site) bool { return s.Stopped && len(s.StopAllowIPs) == 0 }

// A bound hostname must satisfy both pauses when its content site is also stopped.
func intersectStopIPs(a, b []string) []string {
	parse := func(s string) netip.Prefix {
		p, e := netip.ParsePrefix(s)
		if e != nil {
			x, e := netip.ParseAddr(s)
			if e == nil {
				return netip.PrefixFrom(x, x.BitLen())
			}
		}
		return p
	}
	out := []string{}
	seen := map[string]bool{}
	for _, x := range a {
		p := parse(x)
		if !p.IsValid() {
			continue
		}
		for _, y := range b {
			q := parse(y)
			if !q.IsValid() || !p.Overlaps(q) {
				continue
			}
			n := p
			if q.Bits() > p.Bits() {
				n = q
			}
			v := n.Masked().String()
			if n.IsSingleIP() {
				v = n.Addr().String()
			}
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}
