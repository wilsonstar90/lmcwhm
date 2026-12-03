package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/geoip"
	"github.com/wilsonstar90/lmcwhm/internal/mcp"
	"github.com/wilsonstar90/lmcwhm/internal/secevents"
)

func networkIPs(ips []string) ([]string, error) {
	if len(ips) < 1 || len(ips) > 64 {
		return nil, mcp.ErrArgs
	}
	out := make([]string, 0, len(ips))
	for _, value := range ips {
		ip, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || ip.Zone() != "" {
			return nil, mcp.ErrArgs
		}
		out = append(out, ip.Unmap().String())
	}
	return out, nil
}
func (s *Server) addMCPNetworkTools(m *mcp.Server) {
	add := func(name, desc string, schema map[string]any, h func(context.Context, json.RawMessage) (any, error)) {
		m.AddTool(mcp.Tool{Name: name, Title: name, Description: desc, Scope: mcp.ScopeRead, Schema: schema, Handler: h})
	}
	O, S, I := mcp.Object, mcp.Str, mcp.Int
	if s.Firewall != nil {
		add("list_ip_entries", "All configured IP lists, including manual block/allow, crawler/CDN trust feeds, public feeds and automatic bans. Paginated; follow has_more with offset + returned item count. Expired entries are excluded by default.", O(map[string]any{"list": S("optional list", "block", "allow", "trust"), "source": S("optional exact source, e.g. manual, feed:googlebot, autoban, crowdsec; feed selects every feed"), "q": S("IP or remark substring"), "offset": I("pagination offset", 0, 1<<30), "limit": I("page size; default 100", 1, 500), "include_expired": mcp.Bool("include stored expired entries")}), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				List, Source, Q string
				Offset, Limit   int
				IncludeExpired  bool `json:"include_expired"`
			}
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			if a.Offset < 0 || a.Limit < 0 || a.Limit > 500 || a.List != "" && a.List != "block" && a.List != "allow" && a.List != "trust" {
				return nil, mcp.ErrArgs
			}
			return s.Firewall.QueryIPs(ctx, firewall.IPFilter{List: a.List, Source: a.Source, Query: a.Q, Offset: a.Offset, Limit: a.Limit, IncludeExpired: a.IncludeExpired})
		})
		add("list_ip_feeds", "IP feed catalog, crawler/CDN groups, enabled and custom sources, counts, refresh status and scheduled refresh jobs. Change subscriptions/custom sources using PUT /firewall/feeds; refresh using POST /firewall/feeds/refresh. Downloaded rows are source-owned, not manual allow entries.", nil, func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct{}
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			return s.feedsView(ctx), nil
		})
		add("list_security_patterns", "Read all UA or URL allow/block patterns, including match mode, enabled state, remark and IDs. Use the existing /firewall/patterns CRUD/import APIs to edit them.", O(map[string]any{"kind": S("optional pattern kind", "ua", "url"), "list": S("optional list", "allow", "block")}), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct{ Kind, List string }
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			if a.Kind != "" && a.Kind != "ua" && a.Kind != "url" || a.List != "" && a.List != "block" && a.List != "allow" {
				return nil, mcp.ErrArgs
			}
			return s.Firewall.Patterns(ctx, a.Kind, a.List)
		})
		add("cloud_firewall_rules", "Read actual Linode network firewall rules or one Cloudflare zone's IP Access Rules, including non-lmcwhm rules. Does not read every Cloudflare WAF/Ruleset product. For Cloudflare follow next_page until 0. No cloud modifications.", O(map[string]any{"provider": S("cloud provider", "linode", "cloudflare"), "zone_id": S("Cloudflare zone ID; required for Cloudflare"), "firewall_id": I("Linode firewall ID; omit to use configured firewall", 1, 1<<30), "page": I("Cloudflare page; default 1", 1, 1<<30), "size": I("Cloudflare page size; default 100", 1, 100)}, "provider"), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Provider   string
				ZoneID     string `json:"zone_id"`
				FirewallID int    `json:"firewall_id"`
				Page, Size int
			}
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			if a.Provider != "linode" && a.Provider != "cloudflare" || a.Page < 0 || a.Size < 0 || a.Size > 100 || a.FirewallID < 0 {
				return nil, mcp.ErrArgs
			}
			q := map[string]string{"provider": a.Provider}
			if a.ZoneID != "" {
				q["zone_id"] = a.ZoneID
			}
			if a.FirewallID > 0 {
				q["firewall_id"] = strconv.Itoa(a.FirewallID)
			}
			if a.Page > 0 {
				q["page"] = strconv.Itoa(a.Page)
			}
			if a.Size > 0 {
				q["size"] = strconv.Itoa(a.Size)
			}
			args, _ := json.Marshal(map[string]any{"path": "/firewall/cloud/rules", "query": q})
			return s.callMCPAPI(ctx, args)
		})
		add("ip_investigation", "Read one IP's current list/CIDR matches and precedence, local country/ASN, and stored security events with matched rules/messages over the last 30 days. Events are paginated. Current policy is separate from historical events; unlogged kernel/cloud drops are not inferred. Does not collect logs or trigger auto-bans.", O(map[string]any{"ip": S("IPv4 or IPv6 address"), "limit": I("event page size; default 100", 1, 1000), "offset": I("event offset", 0, 1<<30)}, "ip"), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				IP            string
				Limit, Offset int
			}
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			ips, err := networkIPs([]string{a.IP})
			if err != nil || a.Offset < 0 || a.Limit < 0 || a.Limit > 1000 {
				return nil, mcp.ErrArgs
			}
			policy, err := s.Firewall.AddressStatuses(ctx, ips)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"ip": ips[0], "policy": policy[ips[0]], "geoip_available": s.GeoIP != nil, "events_available": s.Events != nil, "event_offset": a.Offset, "event_limit": clampInt(a.Limit, 100, 1000)}
			exemptions, err := s.Firewall.Exemptions(ctx)
			if err != nil {
				return nil, err
			}
			matches := []firewall.Exemption{}
			addr := netip.MustParseAddr(ips[0])
			for _, x := range exemptions {
				p, _, err := firewall.NormIP(x.IP)
				if err == nil && p.Contains(addr) {
					matches = append(matches, x)
				}
			}
			decisions, total, err := s.Firewall.DecisionPage(ctx, 50, a.Offset, ips[0])
			if err != nil {
				return nil, err
			}
			out["exemptions"], out["auto_decisions"], out["decision_total"], out["decision_limit"], out["apply"] = matches, decisions, total, 50, s.Firewall.ApplyStates()
			if s.GeoIP != nil {
				out["geo"] = s.GeoIP.Lookup(ips[0])
				out["geoip_database"] = s.GeoIP.Status()
			}
			if s.Events != nil {
				page, err := s.Events.Query(ctx, secevents.Filter{From: time.Now().AddDate(0, 0, -30).Unix(), IP: ips[0], Limit: clampInt(a.Limit, 100, 1000), Offset: a.Offset})
				if err != nil {
					return nil, err
				}
				out["events"] = page
				out["events_has_more"] = int64(a.Offset+len(page.Items)) < page.Total
			}
			return out, nil
		})
	}
	if s.GeoIP != nil {
		add("ip_geolocation", "Read country ISO code, ASN, organisation and available city/region from local GeoIP databases. No IP is sent to an external lookup service. Database status makes missing data explicit.", O(map[string]any{"ips": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 64}}, "ips"), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct{ IPs []string }
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			ips, err := networkIPs(a.IPs)
			if err != nil {
				return nil, err
			}
			out := map[string]geoip.Info{}
			for _, ip := range ips {
				out[ip] = s.GeoIP.Lookup(ip)
			}
			return map[string]any{"database": s.GeoIP.Status(), "items": out}, nil
		})
	}
	if s.Events != nil {
		add("security_events", "Paginated stored security events: IP, country is available separately, action, WAF/rule/list/protection source, triggered rule IDs and messages. Defaults to the last 30 days; from/to are optional Unix seconds, to exclusive. Retention and total/offset bound what can be retrieved. Read-only: no collection or auto-ban side effects.", O(map[string]any{"ip": S("optional exact IP"), "site": S("optional site"), "source": S("optional source"), "action": S("optional action"), "category": S("event category; default security", "security", "infrastructure", "all"), "request_id": S("correlate Edge and WAF records for one request"), "q": S("optional keyword"), "from": I("inclusive Unix seconds; default 30 days ago", 0, 1<<53), "to": I("exclusive Unix seconds; default now", 0, 1<<53), "limit": I("page size; default 100", 1, 1000), "offset": I("pagination offset", 0, 1<<30)}), func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				IP, Site, Source, Action, Q, Category string
				RequestID                             string `json:"request_id"`
				From, To                              int64
				Limit, Offset                         int
			}
			if err := mcp.Args(raw, &a); err != nil {
				return nil, err
			}
			if a.Limit < 0 || a.Limit > 1000 || a.Offset < 0 || a.From < 0 || a.To < 0 || a.To > 0 && a.From >= a.To {
				return nil, mcp.ErrArgs
			}
			if a.IP != "" {
				ips, err := networkIPs([]string{a.IP})
				if err != nil {
					return nil, err
				}
				a.IP = ips[0]
			}
			if a.From == 0 {
				a.From = time.Now().AddDate(0, 0, -30).Unix()
			}
			if a.To > 0 && a.To <= a.From {
				return nil, fmt.Errorf("%w: invalid event time range", mcp.ErrArgs)
			}
			page, err := s.Events.Query(ctx, secevents.Filter{From: a.From, To: a.To, IP: a.IP, Site: a.Site, Source: a.Source, Action: a.Action, Category: a.Category, RequestID: a.RequestID, Q: a.Q, Limit: clampInt(a.Limit, 100, 1000), Offset: a.Offset})
			if err != nil {
				return nil, err
			}
			return map[string]any{"page": page, "offset": a.Offset, "limit": clampInt(a.Limit, 100, 1000), "has_more": int64(a.Offset+len(page.Items)) < page.Total}, nil
		})
	}
}
