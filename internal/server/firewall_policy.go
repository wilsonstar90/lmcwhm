package server

import (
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
	writeJSON(w, 200, map[string]any{"exemptions": xs, "decisions": ds, "total": total, "limit": 50, "apply": s.Firewall.ApplyStates()})
}
func (s *Server) handleSaveExemption(w http.ResponseWriter, r *http.Request) {
	var x firewall.Exemption
	if err := decode(r, &x); err != nil {
		writeErr(w, 400, err)
		return
	}
	out, err := s.Firewall.SaveExemption(r.Context(), x)
	if err != nil {
		writeFWErr(w, err)
		return
	}
	s.auditCat(r, "security", "firewall.exemption.save", x.Scope+" "+out.IP)
	writeJSON(w, 200, out)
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
