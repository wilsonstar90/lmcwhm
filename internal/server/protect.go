package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wilsonstar90/lmcwhm/internal/protect"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

// Website protection (網站防護) and dedicated rules (專屬規則).

func (s *Server) protectRoutes(r chi.Router) {
	if s.Protect == nil {
		return
	}
	r.Get("/protect/sites", s.handleProtectSites)
	r.Put("/protect/sites", s.handlePutProtectSites)
	r.Post("/protect/sites/preview", s.handlePreviewProtectSites)
	r.Post("/protect/sites/rollback", s.handleRollbackProtectSites)
	r.Get("/protect/sites/history", s.handleProtectHistory)
	r.Get("/security/events", s.handleSecEvents)
	r.Get("/security/autoban", s.handleAutoBan)
	r.Put("/security/autoban", s.handlePutAutoBan)
	r.Get("/protect/settings", s.handleProtectSettings)
	r.Put("/protect/settings", s.handlePutProtectSettings)
	r.Get("/protect/rules", s.handleProtectRules)
	r.Post("/protect/rules", s.handleSaveProtectRule)
	r.Put("/protect/rules/{id}", s.handleSaveProtectRule)
	r.Post("/protect/rules/{id}/enabled", s.handleProtectRuleEnabled)
	r.Post("/protect/rules/{id}/action", s.handleProtectRuleAction)
	r.Post("/protect/rules/{id}/delete", s.handleDeleteProtectRule)
	r.Post("/protect/rules/{id}/reset", s.handleResetProtectRule)
	r.Post("/protect/rules/preview", s.handlePreviewProtectRule)
}

func writeProtectErr(w http.ResponseWriter, err error) {
	writeCodedErr(w, err, protect.ErrNotFound)
}

type protectRow struct {
	Domain    string             `json:"domain"`
	Aliases   []string           `json:"aliases"`
	Type      string             `json:"type"`
	Supported bool               `json:"supported"` // passthrough sites end TLS elsewhere
	Proxied   bool               `json:"proxied"`   // Cloudflare proxied DNS
	Protect   webenv.SiteProtect `json:"protect"`
	Blocked   int64              `json:"blocked"`     // all kept statistics
	Blocked24 int64              `json:"blocked_24h"` // last 24 hours
}

// blockedBy sums the refused requests per domain since from (0 = all kept).
func (s *Server) blockedBy(ctx context.Context, from int64) map[string]int64 {
	out := map[string]int64{}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT domain, COALESCE(SUM(blocked), 0) FROM site_stats_hourly WHERE hour >= ? GROUP BY domain`, from)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var n int64
		if rows.Scan(&d, &n) == nil {
			out[d] = n
		}
	}
	return out
}

func (s *Server) handleProtectSites(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sites, err := s.Sites.List(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	saved, err := s.Protect.Sites(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	all, day := s.blockedBy(ctx, 0), s.blockedBy(ctx, time.Now().Add(-24*time.Hour).Unix())
	rows := make([]protectRow, 0, len(sites))
	for _, x := range sites {
		p, ok := saved[x.Domain]
		if !ok {
			p = protect.Default
		}
		rows = append(rows, protectRow{Domain: x.Domain, Aliases: x.Aliases, Type: x.Type, Supported: !x.Passthrough, Proxied: x.DNSProxied,
			Protect: p, Blocked: all[x.Domain], Blocked24: day[x.Domain]})
	}
	st := s.Protect.Settings(ctx)
	info := map[string]any{"rules_on": st.RulesOn, "spiders": s.Protect.SpiderTokens(ctx), "has_asn": s.GeoIP != nil && s.GeoIP.ASNBuilt() > 0}
	writeJSON(w, http.StatusOK, map[string]any{"sites": rows, "info": info})
}

func (s *Server) handlePutProtectSites(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items   map[string]webenv.SiteProtect `json:"items"`
		Version string                        `json:"version"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for domain := range in.Items {
		var n int
		if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM sites WHERE domain=? AND passthrough=0`, domain).Scan(&n); err != nil || n != 1 {
			writeProtectErr(w, protect.ErrBadSettings)
			return
		}
	}
	if in.Version == "" {
		if r.Context().Value(mcpAPIUserKey{}) != nil || r.Header.Get("X-Lmcwhm-Policy-Version") == "required" {
			writeErr(w, 428, errors.New("protect.version_required"))
			return
		}
		w.Header().Set("Warning", `299 lmcwhm "Unversioned policy write is deprecated"`)
		s.auditCat(r, "security", "protect.legacy_unversioned", r.URL.Path)
	}
	if err := s.Protect.SaveSitesExpected(r.Context(), in.Items, in.Version); err != nil {
		if errors.Is(err, protect.ErrChanged) {
			writeErr(w, 409, err)
		} else {
			writeProtectErr(w, err)
		}
		return
	}
	names := make([]string, 0, len(in.Items))
	for d := range in.Items {
		names = append(names, d)
	}
	s.auditCat(r, "security", "protect.sites", strings.Join(names, ", "))
	s.applyPatterns(w, r, map[string]bool{"ok": true})
}

func (s *Server) handleProtectSettings(w http.ResponseWriter, r *http.Request) {
	st := s.Protect.Settings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"settings": st, "idc_ranges": s.Protect.IDCCount(r.Context())})
}

func (s *Server) handlePutProtectSettings(w http.ResponseWriter, r *http.Request) {
	var in protect.Settings
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st, err := s.Protect.SaveSettings(r.Context(), in)
	if err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.settings", "rules="+strconv.FormatBool(st.RulesOn))
	s.applyPatterns(w, r, map[string]any{"settings": st})
}

func (s *Server) handleProtectRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Protect.Rules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "rules_on": s.Protect.Settings(r.Context()).RulesOn,
		"fields": keys(webenv.Fields), "ops": keys(webenv.Ops)})
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (s *Server) handleSaveProtectRule(w http.ResponseWriter, r *http.Request) {
	var in protect.Rule
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.ID = idParam(r)
	rule, err := s.Protect.SaveRule(r.Context(), in)
	if err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.rule", rule.Code+" "+rule.Name)
	s.applyPatterns(w, r, rule)
}

func (s *Server) handleProtectRuleEnabled(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Protect.SetEnabled(r.Context(), idParam(r), in.Enabled); err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.rule_enabled", strconv.FormatInt(idParam(r), 10)+"="+strconv.FormatBool(in.Enabled))
	s.applyPatterns(w, r, map[string]bool{"ok": true})
}

func (s *Server) handleProtectRuleAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.Protect.SetAction(r.Context(), idParam(r), in.Action); err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.rule_action", strconv.FormatInt(idParam(r), 10)+"="+in.Action)
	s.applyPatterns(w, r, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteProtectRule(w http.ResponseWriter, r *http.Request) {
	if err := s.Protect.DeleteRule(r.Context(), idParam(r)); err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.rule_delete", strconv.FormatInt(idParam(r), 10))
	s.applyPatterns(w, r, map[string]bool{"ok": true})
}

func (s *Server) handleResetProtectRule(w http.ResponseWriter, r *http.Request) {
	if err := s.Protect.ResetRule(r.Context(), idParam(r)); err != nil {
		writeProtectErr(w, err)
		return
	}
	s.auditCat(r, "security", "protect.rule_reset", strconv.FormatInt(idParam(r), 10))
	s.applyPatterns(w, r, map[string]bool{"ok": true})
}

// handlePreviewProtectRule shows a rule as the edge config will read it.
func (s *Server) handlePreviewProtectRule(w http.ResponseWriter, r *http.Request) {
	var in protect.Rule
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	code := in.Code
	if code == "" {
		code = "new"
	}
	er := webenv.EdgeRule{Code: code, All: in.All, Detect: in.Action == "detect", Status: in.Status}
	for _, c := range in.Conds {
		er.Conds = append(er.Conds, webenv.EdgeCond{Field: c.Field, Op: c.Op, Negate: c.Negate, Values: c.Values})
	}
	b, _ := json.MarshalIndent(in.Conds, "", "  ")
	writeJSON(w, http.StatusOK, map[string]string{"haproxy": s.Sites.Env.RulePreview(er), "json": string(b)})
}

func (s *Server) handlePreviewProtectSites(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items map[string]webenv.SiteProtect `json:"items"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err)
		return
	}
	current, err := s.Protect.Sites(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	changes := []map[string]any{}
	beforeItems := map[string]webenv.SiteProtect{}
	for domain, next := range in.Items {
		var n int
		if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM sites WHERE domain=? AND passthrough=0`, domain).Scan(&n); err != nil || n != 1 || next.CC < 0 || next.CC > 100000 || !webenv.ValidHeaders(next.CDNHeaders) {
			writeProtectErr(w, protect.ErrBadSettings)
			return
		}
		before, ok := current[domain]
		if !ok {
			before = protect.Default
		}
		beforeItems[domain] = before
		changes = append(changes, map[string]any{"site": domain, "before": before, "after": next})
	}
	writeJSON(w, 200, map[string]any{"changes": changes, "applied": false, "version": protect.SiteVersion(beforeItems)})
}

// Legacy blind rollback cannot safely overwrite newer edits. Restore a selected
// history snapshot through preview + versioned PUT /protect/sites instead.
func (s *Server) handleRollbackProtectSites(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusGone, errors.New("protect.rollback_preview_required"))
}

func (s *Server) handleProtectHistory(w http.ResponseWriter, r *http.Request) {
	xs, err := s.Protect.History(r.Context(), 50, intParam(r, "offset", 0, 1<<30))
	if err != nil {
		writeProtectErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": xs, "limit": 50})
}
