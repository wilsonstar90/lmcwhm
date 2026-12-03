package cfdns

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Zone-level security: IP Access Rules (block at Cloudflare's edge) and the
// Security Level ("under_attack" = I'm Under Attack mode).

// AccessNote marks the access rules lmcwhm owns, so others are never touched.
const AccessNote = "lmcwhm"

// Zones lists every zone the token can read.
func (c *Client) Zones(ctx context.Context) ([]Zone, error) {
	var all []Zone
	for page := 1; page <= 20; page++ {
		var zones []Zone
		if err := c.do(ctx, http.MethodGet, "/zones?per_page=50&page="+strconv.Itoa(page), nil, &zones); err != nil {
			return nil, err
		}
		all = append(all, zones...)
		if len(zones) < 50 {
			return all, nil
		}
		if page == 20 {
			return nil, fmt.Errorf("cloudflare: zone inventory exceeds pagination limit; no sync performed")
		}
	}
	return all, nil
}

func (c *Client) SecurityLevel(ctx context.Context, zoneID string) (string, error) {
	var r struct {
		Value string `json:"value"`
	}
	err := c.do(ctx, http.MethodGet, "/zones/"+zoneID+"/settings/security_level", nil, &r)
	return r.Value, err
}

// SetSecurityLevel: off | essentially_off | low | medium | high | under_attack.
func (c *Client) SetSecurityLevel(ctx context.Context, zoneID, level string) error {
	return c.do(ctx, http.MethodPatch, "/zones/"+zoneID+"/settings/security_level", map[string]string{"value": level}, nil)
}

type AccessRule struct {
	ID            string `json:"id"`
	Mode          string `json:"mode"`
	Notes         string `json:"notes"`
	Configuration struct {
		Target string `json:"target"`
		Value  string `json:"value"`
	} `json:"configuration"`
}

// accessTarget maps an address or CIDR to Cloudflare's target type. Cloudflare
// accepts IPv4 /16 and /24 and IPv6 /32, /48 and /64 ranges only.
func accessTarget(v string) (string, string, bool) {
	if a, err := netip.ParseAddr(v); err == nil {
		if a.Is4() || a.Is4In6() {
			return "ip", a.Unmap().String(), true
		}
		return "ip6", a.String(), true
	}
	p, err := netip.ParsePrefix(v)
	if err != nil {
		return "", "", false
	}
	b := p.Bits()
	if p.Addr().Is4() && b == 32 || p.Addr().Is6() && b == 128 {
		return accessTarget(p.Addr().String())
	}
	if p.Addr().Is4() && (b == 16 || b == 24) || p.Addr().Is6() && (b == 32 || b == 48 || b == 64) {
		return "ip_range", p.Masked().String(), true
	}
	return "", "", false
}

// AccessRules lists the access rules lmcwhm created in a zone.
func (c *Client) AccessRules(ctx context.Context, zoneID string) ([]AccessRule, error) {
	var out []AccessRule
	for page := 1; page <= 50; page++ {
		var rules []AccessRule
		q := url.Values{"notes": {AccessNote}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if err := c.do(ctx, http.MethodGet, "/zones/"+zoneID+"/firewall/access_rules/rules?"+q.Encode(), nil, &rules); err != nil {
			return nil, err
		}
		for _, r := range rules {
			if r.Notes == AccessNote {
				out = append(out, r)
			}
		}
		if len(rules) < 100 {
			return out, nil
		}
		if page == 50 {
			return nil, fmt.Errorf("cloudflare: access-rule inventory exceeds pagination limit; no sync performed")
		}
	}
	return out, nil
}

// SyncBlocks makes the zone's lmcwhm block rules match ips exactly; addresses
// Cloudflare cannot express (e.g. a /20) are returned as skipped.
func (c *Client) SyncBlocks(ctx context.Context, zoneID string, ips []string) (added, removed int, skipped []string, err error) {
	return c.SyncAccess(ctx, zoneID, ips, nil)
}

// SyncAccess makes the zone's lmcwhm access rules exactly: "block" for
// blocks and "whitelist" (allow) for allows. An address on both lists is
// allowed. Wider allows containing narrower blocks are rejected because
// IP Access Rules cannot preserve the local longest-prefix precedence.
func (c *Client) SyncAccess(ctx context.Context, zoneID string, blocks, allows []string) (added, removed int, skipped []string, err error) {
	// IP Access Rules cannot express a narrower block inside a wider allow
	// consistently with the local longest-prefix policy. Refuse that sync,
	// retaining existing cloud state rather than claiming equivalent protection.
	prefix := func(s string) (netip.Prefix, bool) {
		if a, err := netip.ParseAddr(strings.TrimSpace(s)); err == nil {
			a = a.Unmap()
			return netip.PrefixFrom(a, a.BitLen()), true
		}
		p, err := netip.ParsePrefix(strings.TrimSpace(s))
		return p.Masked(), err == nil
	}
	for _, a := range allows {
		for _, b := range blocks {
			p, ok := prefix(a)
			q, valid := prefix(b)
			if ok && valid && p.Overlaps(q) && p.Bits() < q.Bits() {
				return 0, 0, nil, fmt.Errorf("cloudflare: overlapping allow %s and narrower block %s cannot preserve local precedence", a, b)
			}
		}
	}
	have, err := c.AccessRules(ctx, zoneID)
	if err != nil {
		return 0, 0, nil, err
	}
	type want struct{ target, mode string }
	wanted := map[string]want{} // value -> rule
	for _, l := range []struct {
		ips  []string
		mode string
	}{{blocks, "block"}, {allows, "whitelist"}} {
		for _, ip := range l.ips {
			if t, v, ok := accessTarget(strings.TrimSpace(ip)); ok {
				wanted[v] = want{t, l.mode}
			} else {
				skipped = append(skipped, ip)
			}
		}
	}
	var obsolete []AccessRule
	for _, r := range have {
		_, canonical, _ := accessTarget(r.Configuration.Value)
		if w, ok := wanted[canonical]; ok {
			if w.mode != r.Mode {
				// Change the mode in place: deleting first opens a protection gap.
				if err := c.do(ctx, http.MethodPatch, "/zones/"+zoneID+"/firewall/access_rules/rules/"+r.ID,
					map[string]string{"mode": w.mode, "notes": AccessNote}, nil); err != nil {
					return added, removed, skipped, err
				}
			}
			delete(wanted, canonical)
			continue
		}
		obsolete = append(obsolete, r)
	}
	// Complete additions before deleting obsolete rules. A failed write leaves
	// existing protections intact; the next reconciliation retries from reality.
	for v, w := range wanted {
		body := map[string]any{"mode": w.mode, "notes": AccessNote, "configuration": map[string]string{"target": w.target, "value": v}}
		if err := c.do(ctx, http.MethodPost, "/zones/"+zoneID+"/firewall/access_rules/rules", body, nil); err != nil {
			return added, removed, skipped, err
		}
		added++
	}
	for _, r := range obsolete {
		if err := c.do(ctx, http.MethodDelete, "/zones/"+zoneID+"/firewall/access_rules/rules/"+r.ID, nil, nil); err != nil {
			return added, removed, skipped, err
		}
		removed++
	}
	return added, removed, skipped, nil
}

// AccessRulesPage reads ALL IP Access Rules in one zone, including rules owned
// by other administrators. Unlike AccessRules it never filters on AccessNote;
// the synchronisation write path deliberately keeps using AccessRules.
func (c *Client) AccessRulesPage(ctx context.Context, zoneID string, page, size int) ([]AccessRule, error) {
	q := url.Values{"per_page": {strconv.Itoa(size)}, "page": {strconv.Itoa(page)}}
	out := []AccessRule{}
	err := c.do(ctx, http.MethodGet, "/zones/"+zoneID+"/firewall/access_rules/rules?"+q.Encode(), nil, &out)
	return out, err
}

// VerifyAccess reads back only lmcwhm-owned rules. A successful HTTP write
// alone is not proof that the provider now holds the intended policy.
func (c *Client) VerifyAccess(ctx context.Context, zone string, blocks, allows []string) error {
	want := map[string]string{}
	for _, v := range blocks {
		if _, k, ok := accessTarget(v); ok {
			want[k] = "block"
		}
	}
	for _, v := range allows {
		if _, k, ok := accessTarget(v); ok {
			want[k] = "whitelist"
		}
	}
	have, err := c.AccessRules(ctx, zone)
	if err != nil {
		return err
	}
	for _, r := range have {
		_, k, ok := accessTarget(r.Configuration.Value)
		if !ok || want[k] != r.Mode {
			return fmt.Errorf("cloudflare: read-back policy mismatch")
		}
		delete(want, k)
	}
	if len(want) > 0 {
		return fmt.Errorf("cloudflare: read-back policy incomplete")
	}
	return nil
}
