package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wilsonstar90/lmcwhm/internal/auth"
	"github.com/wilsonstar90/lmcwhm/internal/terminal"
)

func TestSSHTicketRequiresPanelPasswordAndExclusiveTarget(t *testing.T) {
	e := newEnv(t, nil)
	e.srv.Term = terminal.New()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		name, body, code string
		status           int
	}{
		{"valid", `{"password":"password123","ssh":{"host":"example.com","user":"deploy","port":2222}}`, "", 200},
		{"bad password", `{"password":"wrong","ssh":{"host":"example.com","user":"deploy","port":22}}`, "auth.bad_password", 400},
		{"bad host", `{"password":"password123","ssh":{"host":"ssh://example.com","user":"root"}}`, "terminal.invalid_ssh", 400},
		{"mixed container", `{"password":"password123","container":"web","ssh":{"host":"example.com","user":"root"}}`, "terminal.invalid_target", 400},
		{"mixed shell", `{"password":"password123","shell":"sh","ssh":{"host":"example.com","user":"root"}}`, "terminal.invalid_target", 400},
		{"mixed root", `{"password":"password123","root":true,"ssh":{"host":"example.com","user":"root"}}`, "terminal.invalid_target", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/terminal/ticket", strings.NewReader(tc.body))
			r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{User: auth.User{ID: 1, Username: "admin"}}))
			w := httptest.NewRecorder()
			e.srv.handleTerminalTicket(w, r)
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status {
				t.Fatalf("status %d want %d", w.Code, tc.status)
			}
			if tc.status == http.StatusOK {
				ticket, err := e.srv.Term.Redeem(body["ticket"], "admin")
				if err != nil || ticket.SSH == nil || ticket.SSH.User != "deploy" || ticket.SSH.Port != 2222 {
					t.Fatalf("ticket: %+v %v", ticket, err)
				}
				if len(body) != 1 {
					t.Error("ticket response contains unexpected fields")
				}
			} else if body["code"] != tc.code {
				t.Fatalf("code %s want %s", body["code"], tc.code)
			}
		})
	}
}
