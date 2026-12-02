package server

import (
	"context"
	"errors"
	"github.com/wilsonstar90/lmcwhm/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTerminalEndAuditSurvivesDisconnect(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "closed", true: "failed"}[fail], func(t *testing.T) {
			e := newEnv(t, nil)
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), sessionKey, auth.Session{User: auth.User{Username: "operator"}}))
			cancel()
			r := httptest.NewRequest("GET", "/terminal/ws", nil).WithContext(ctx)
			r.RemoteAddr = "203.0.113.8:1234"
			var serveErr error
			if fail {
				serveErr = errors.New("sensitive shell output")
			}
			e.srv.recordTerminalEnd(r, "host", time.Now().Add(-2*time.Second), serveErr)
			rows, total, err := e.srv.Audit.ListCategory(context.Background(), 20, 0, "terminal")
			want := "terminal.close"
			if fail {
				want = "terminal.failed"
			}
			if err != nil || total != 1 || len(rows) != 1 {
				t.Fatalf("audit: %#v %d %v", rows, total, err)
			}
			row := rows[0]
			if row.Action != want || row.Username != "operator" || row.IP != "203.0.113.8" || !strings.HasPrefix(row.Detail, "host duration_s=") || strings.Contains(row.Detail, "sensitive") {
				t.Fatalf("session metadata: %#v", row)
			}
		})
	}
}

func TestTerminalPasswordRejectionAudit(t *testing.T) {
	e := newEnv(t, nil)
	r := httptest.NewRequest("POST", "/terminal/ticket", strings.NewReader(`{"Password":"synthetic-wrong-password"}`))
	r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{User: auth.User{ID: 1, Username: "admin"}}))
	w := httptest.NewRecorder()
	e.srv.handleTerminalTicket(w, r)
	rows, total, err := e.srv.Audit.ListCategory(context.Background(), 20, 0, "terminal")
	if w.Code != http.StatusBadRequest || err != nil || total != 1 || len(rows) != 1 || rows[0].Action != "terminal.denied" || rows[0].Detail != "password_rejected" {
		t.Fatalf("rejected attempt: status=%d rows=%#v total=%d err=%v", w.Code, rows, total, err)
	}
}
