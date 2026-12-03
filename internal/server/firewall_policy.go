package server

import (
	"errors"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"net/http"
	"strconv"
)

func (s *Server) handleFirewallPolicy(w http.ResponseWriter, r *http.Request) {
	xs, err := s.Firewall.Exemptions(r.Context())
	if err != nil {
		writeFWErr(w, err)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	ds, total, err := s.Firewall.DecisionPage(r.Context(), 50, offset)
	if err != nil {
		writeFWErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"exemptions": xs, "decisions": ds, "total": total, "limit": 50, "apply": s.Firewall.ApplyStates(), "cloud": firewall.LastSync(), "checks": s.Firewall.Checks()})
}
func (s *Server) handleSaveExemption(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusGone, errors.New("fw.use_unified_allowlist"))
}
func (s *Server) handleDeleteExemption(w http.ResponseWriter, r *http.Request) {
	if err := s.Firewall.DeleteExemption(r.Context(), idParam(r)); err != nil {
		writeFWErr(w, err)
		return
	}
	s.auditCat(r, "security", "firewall.exemption.delete", r.URL.Path)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) handleDeleteDecision(w http.ResponseWriter, r *http.Request) {
	if err := s.Firewall.DeleteDecision(r.Context(), idParam(r)); err != nil {
		writeFWErr(w, err)
		return
	}
	s.auditCat(r, "security", "firewall.autoban.remove", r.URL.Path)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleFirewallHistory(w http.ResponseWriter, r *http.Request) {
	xs, err := s.Firewall.History(r.Context(), r.URL.Query().Get("ip"), intParam(r, "offset", 0, 1<<30))
	if err != nil {
		writeFWErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": xs, "limit": 50})
}
