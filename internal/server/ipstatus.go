package server

import (
	"net/http"
	"net/netip"
	"strings"
)

func (s *Server) handleIPStatuses(w http.ResponseWriter, r *http.Request) {
	// Network policy details require security permission even from monitor views.
	if !sessionFrom(r).User.Can("security") {
		writeErr(w, http.StatusForbidden, errForbidden)
		return
	}
	ips := strings.Split(r.URL.Query().Get("ips"), ",")
	if len(ips) > 64 {
		writeErr(w, http.StatusBadRequest, errBadRequest)
		return
	}
	for _, ip := range ips {
		if _, err := netip.ParseAddr(ip); err != nil {
			writeErr(w, http.StatusBadRequest, errBadRequest)
			return
		}
	}
	if s.Firewall == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": map[string]any{}})
		return
	}
	statuses, err := s.Firewall.AddressStatuses(r.Context(), ips)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": statuses})
}
