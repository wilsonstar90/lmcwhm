package server

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/wilsonstar90/lmcwhm/internal/settings"
	"net/http/httptest"
	"testing"
)

func TestFirewallMigrationPreviewAndConflict(t *testing.T) {
	e := networkEnv(t)
	ctx := context.Background()
	if _, err := e.srv.Settings.Update(ctx, func(c *settings.Settings) { c.LoginScope = "ip" }); err != nil {
		t.Fatal(err)
	}
	_, err := e.srv.Store.DB.Exec(`INSERT INTO settings(key,value) VALUES('auto_ban','{"enabled":true,"scope":"global","mode":"enforce","threshold":17,"sites":{"a.test":{"enabled":true,"threshold":9}}}')`)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	e.srv.handleFirewallMigration(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var preview struct {
		Version string
		Applied bool
	}
	json.Unmarshal(w.Body.Bytes(), &preview)
	if preview.Applied || e.srv.Settings.Get().LoginScope != "ip" {
		t.Fatal("preview changed policy")
	}
	post := func(version string) int {
		b, _ := json.Marshal(map[string]any{"version": version, "login": true, "autoban": true})
		w := httptest.NewRecorder()
		e.srv.handleApplyFirewallMigration(w, httptest.NewRequest("POST", "/", bytes.NewReader(b)))
		return w.Code
	}
	if code := post("stale"); code != 409 {
		t.Fatal("stale preview accepted", code)
	}
	if code := post(preview.Version); code != 200 {
		t.Fatal("valid migration rejected", code)
	}
	if e.srv.Settings.Get().LoginScope != "account_ip" {
		t.Fatal("manager not reloaded")
	}
	var raw string
	e.srv.Store.DB.QueryRow(`SELECT value FROM settings WHERE key='auto_ban'`).Scan(&raw)
	var got map[string]any
	json.Unmarshal([]byte(raw), &got)
	if got["scope"] != "site" || got["mode"] != "observe" || got["threshold"] != float64(17) || got["enabled"] != true || got["sites"] == nil {
		t.Fatal("migration lost existing settings", got)
	}
	if code := post(preview.Version); code != 409 {
		t.Fatal("replayed stale preview", code)
	}
}
