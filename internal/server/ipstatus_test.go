package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wilsonstar90/lmcwhm/internal/auth"
)

func TestIPStatusRequiresSecurityPermission(t *testing.T) {
	s := &Server{}
	for _, route := range []string{"/security/ip-status", "/sitemonitor/ip-status"} {
		r := httptest.NewRequest("GET", route+"?ips=203.0.113.1", nil)
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{User: auth.User{Username: "site-operator", Perms: []string{"sitemonitor"}}}))
		w := httptest.NewRecorder()
		s.handleIPStatuses(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s: status %d", route, w.Code)
		}
	}
}
func TestIPStatusInputBounds(t *testing.T) {
	s := &Server{}
	for _, query := range []string{"", "not-an-ip", strings.Repeat("203.0.113.1,", 64) + "203.0.113.2"} {
		r := httptest.NewRequest("GET", "/security/ip-status?ips="+query, nil)
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{User: auth.User{IsAdmin: true}}))
		w := httptest.NewRecorder()
		s.handleIPStatuses(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid input status %d", w.Code)
		}
	}
}
