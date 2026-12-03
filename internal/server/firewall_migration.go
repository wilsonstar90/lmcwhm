package server

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

func migrationVersion(panel, autoban string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(panel+"\x00"+autoban)))
}
func (s *Server) handleFirewallMigration(w http.ResponseWriter, r *http.Request) {
	var panel, autoban string
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM settings WHERE key='panel'`).Scan(&panel); err != nil && err != sql.ErrNoRows {
		writeErr(w, 500, err)
		return
	}
	if err := s.Store.DB.QueryRowContext(r.Context(), `SELECT value FROM settings WHERE key='auto_ban'`).Scan(&autoban); err != nil && err != sql.ErrNoRows {
		writeErr(w, 500, err)
		return
	}
	current := map[string]any{"login_scope": s.Settings.Get().LoginScope}
	if s.Events != nil {
		a := s.Events.AutoBanSettings(r.Context())
		current["autoban_scope"] = a.Scope
		current["autoban_mode"] = a.Mode
		current["autoban_enabled"] = a.Enabled
	}
	writeJSON(w, 200, map[string]any{"version": migrationVersion(panel, autoban), "current": current, "proposed": map[string]string{"login_scope": "account_ip", "autoban_scope": "site", "autoban_mode": "observe"}, "address": s.requestAddress(r), "applied": false})
}

func (s *Server) handleApplyFirewallMigration(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version string `json:"version"`
		Login   bool   `json:"login"`
		Autoban bool   `json:"autoban"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.Version == "" || !in.Login && !in.Autoban {
		writeErr(w, 400, errors.New("policy.invalid_migration"))
		return
	}
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer tx.Rollback()
	var panel, autoban string
	for _, entry := range []struct {
		key   string
		value *string
	}{{"panel", &panel}, {"auto_ban", &autoban}} {
		if err = tx.QueryRowContext(r.Context(), `SELECT value FROM settings WHERE key=?`, entry.key).Scan(entry.value); err != nil && err != sql.ErrNoRows {
			writeErr(w, 500, err)
			return
		}
	}
	if migrationVersion(panel, autoban) != in.Version {
		writeErr(w, 409, errors.New("protect.changed"))
		return
	}
	for _, entry := range []struct {
		key, raw string
		change   map[string]any
		enabled  bool
	}{
		{"panel", panel, map[string]any{"login_scope": "account_ip"}, in.Login},
		{"auto_ban", autoban, map[string]any{"scope": "site", "mode": "observe"}, in.Autoban},
	} {
		if !entry.enabled {
			continue
		}
		values := map[string]any{}
		if entry.raw != "" {
			if err = json.Unmarshal([]byte(entry.raw), &values); err != nil {
				writeErr(w, 500, err)
				return
			}
		}
		// Refuse synthesizing incomplete legacy settings; the regular settings
		// editors already provide defaults for installations with no saved row.
		if entry.raw == "" {
			writeErr(w, 409, errors.New("policy.settings_not_saved"))
			return
		}
		for k, v := range entry.change {
			values[k] = v
		}
		body, _ := json.Marshal(values)
		if _, err = tx.ExecContext(r.Context(), `UPDATE settings SET value=? WHERE key=?`, string(body), entry.key); err != nil {
			writeErr(w, 500, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeErr(w, 500, err)
		return
	}
	if in.Login {
		if err = s.Settings.Reload(r.Context()); err != nil {
			writeErr(w, 500, err)
			return
		}
	}
	s.auditCat(r, "security", "firewall.migrate", fmt.Sprintf("login=%t autoban=%t", in.Login, in.Autoban))
	writeJSON(w, 200, map[string]bool{"ok": true})
}
