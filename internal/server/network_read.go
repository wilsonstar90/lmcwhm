package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/wilsonstar90/lmcwhm/internal/cfdns"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/linode"
)

func (s *Server) handleAllFWIPs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if list := q.Get("list"); list != "" && list != "block" && list != "allow" && list != "trust" {
		writeErr(w, http.StatusBadRequest, firewall.ErrBadIP)
		return
	}
	p, err := s.Firewall.QueryIPs(r.Context(), firewall.IPFilter{List: q.Get("list"), Source: q.Get("source"), Query: q.Get("q"), Offset: intParam(r, "offset", 0, 1<<30), Limit: intParam(r, "limit", 100, 500), IncludeExpired: q.Get("include_expired") == "true"})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

var cloudZoneID = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

func (s *Server) handleCloudFirewallRules(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	provider := q.Get("provider")
	switch provider {
	case "linode":
		c, err := s.Firewall.Config(r.Context())
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		id := c.LinodeFirewall
		if raw := q.Get("firewall_id"); raw != "" {
			id, err = strconv.Atoi(raw)
			if err != nil || id < 1 {
				writeErr(w, 400, errBadRequest)
				return
			}
		}
		if id < 1 {
			writeErr(w, 400, errBadRequest)
			return
		}
		rules, err := linode.New(c.LinodeToken).Rules(r.Context(), id)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, apiError{Code: "fw.cloud_read_failed", Params: map[string]any{"provider": provider}})
			return
		}
		writeJSON(w, 200, map[string]any{"provider": provider, "firewall_id": id, "rules": rules})
	case "cloudflare":
		zone := strings.TrimSpace(q.Get("zone_id"))
		if !cloudZoneID.MatchString(zone) {
			writeErr(w, 400, errBadRequest)
			return
		}
		if s.Web == nil {
			writeErr(w, http.StatusServiceUnavailable, cfdns.ErrNoToken)
			return
		}
		config, err := s.Web.Get(r.Context())
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		page := max(intParam(r, "page", 1, 1<<30), 1)
		size := max(intParam(r, "size", 100, 100), 1)
		rules, err := cfdns.New(config.CFToken).AccessRulesPage(r.Context(), zone, page, size)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, apiError{Code: "fw.cloud_read_failed", Params: map[string]any{"provider": provider}})
			return
		}
		next := 0
		if len(rules) == size {
			next = page + 1
		}
		writeJSON(w, 200, map[string]any{"provider": provider, "scope": "zone_ip_access_rules", "zone_id": zone, "items": rules, "page": page, "size": size, "next_page": next})
	default:
		writeErr(w, 400, errBadRequest)
	}
}
