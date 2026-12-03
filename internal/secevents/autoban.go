package secevents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Auto-ban: an address refused Threshold times within Window minutes is
// blocked for BanMinutes. Only the sources picked count; requests that were
// only detected never do, nor do addresses already refused by the IP lists.

const settingsKey = "auto_ban"

type SiteAutoBan struct {
	Enabled    bool     `json:"enabled"`
	Mode       string   `json:"mode"`
	Window     int      `json:"window"`
	Threshold  int      `json:"threshold"`
	BanMinutes int      `json:"ban_minutes"`
	Sources    []string `json:"sources"`
}

type AutoBan struct {
	Scope      string                 `json:"scope"`
	Mode       string                 `json:"mode"`
	Sites      map[string]SiteAutoBan `json:"sites"`
	Enabled    bool                   `json:"enabled"`
	Window     int                    `json:"window"`      // minutes
	Threshold  int                    `json:"threshold"`   // refusals within the window
	BanMinutes int                    `json:"ban_minutes"` // how long the block lasts
	Sources    []string               `json:"sources"`     // waf | rule | list | protection | cc
}

var AutoBanSources = []string{"waf", "rule", "list", "protection", "cc"}

var ErrBadAutoBan = errors.New("autoban.invalid")

func DefaultAutoBan() AutoBan {
	return AutoBan{Scope: "site", Mode: "observe", Sites: map[string]SiteAutoBan{}, Window: 5, Threshold: 10, BanMinutes: 60, Sources: append([]string{}, AutoBanSources...)}
}

func (a *AutoBan) normalize() error {
	// Missing fields from older clients retain their previous semantics.
	if a.Scope == "" {
		a.Scope = "global"
	}
	if a.Mode == "" {
		a.Mode = "enforce"
	}
	if a.Scope != "global" && a.Scope != "site" || a.Mode != "observe" && a.Mode != "enforce" || len(a.Sites) > 2000 {
		return ErrBadAutoBan
	}
	for site, p := range a.Sites {
		if site == "" || strings.ContainsAny(site, " \r\n\t|/") {
			return ErrBadAutoBan
		}
		nested := AutoBan{Enabled: p.Enabled, Mode: p.Mode, Window: p.Window, Threshold: p.Threshold, BanMinutes: p.BanMinutes, Sources: p.Sources}
		if err := nested.normalize(); err != nil {
			return err
		}
		p.Mode, p.Sources = nested.Mode, nested.Sources
		a.Sites[site] = p
	}
	if a.Sites == nil {
		a.Sites = map[string]SiteAutoBan{}
	}
	if a.Window < 1 || a.Window > 1440 || a.Threshold < 2 || a.Threshold > 100000 || a.BanMinutes < 1 || a.BanMinutes > 525600 {
		return ErrBadAutoBan
	}
	seen := map[string]bool{}
	var src []string
	for _, s := range a.Sources {
		ok := false
		for _, k := range AutoBanSources {
			ok = ok || s == k
		}
		if !ok {
			return ErrBadAutoBan
		}
		if !seen[s] {
			seen[s] = true
			src = append(src, s)
		}
	}
	sort.Strings(src)
	if src == nil {
		src = []string{}
	}
	a.Sources = src
	return nil
}

func (sv *Service) AutoBanSettings(ctx context.Context) AutoBan {
	a := DefaultAutoBan()
	var raw string
	if sv.st.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw) == nil {
		a.Scope, a.Mode = "global", "enforce"
		json.Unmarshal([]byte(raw), &a)
	}
	if a.normalize() != nil {
		d := DefaultAutoBan()
		d.Enabled = a.Enabled
		return d
	}
	return a
}

func (sv *Service) SaveAutoBan(ctx context.Context, a AutoBan) (AutoBan, error) {
	if err := a.normalize(); err != nil {
		return a, err
	}
	b, _ := json.Marshal(a)
	_, err := sv.st.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, string(b))
	return a, err
}

// banEligible never derives intent from the public response status/page.
func banEligible(e Event) bool {
	return (e.Action == "blocked" || e.Action == "limited") && e.Rule != "" && e.Source != "ip"
}

// autoBan checks the addresses of a batch of new events.
func (sv *Service) autoBan(ctx context.Context, evs []Event, logf func(string, ...any)) {
	if sv.Ban == nil && sv.Decide == nil {
		return
	}
	base := sv.AutoBanSettings(ctx)
	if !base.Enabled {
		return
	}
	type candidate struct{ ip, site string }
	candidates := map[candidate]bool{}
	for _, e := range evs {
		if !banEligible(e) {
			continue
		}
		site := ""
		if base.Scope == "site" {
			site = e.Site
			if site == "" {
				continue
			}
		}
		candidates[candidate{e.IP, site}] = true
	}
	for c := range candidates {
		a := base
		if p, ok := base.Sites[c.site]; ok && base.Scope == "site" {
			a.Enabled, a.Mode, a.Window, a.Threshold, a.BanMinutes, a.Sources = p.Enabled, p.Mode, p.Window, p.Threshold, p.BanMinutes, p.Sources
		}
		if !a.Enabled || len(a.Sources) == 0 {
			continue
		}
		if sv.Exempt != nil && sv.Exempt(ctx, c.ip) {
			continue
		}
		since := sv.now().Add(-time.Duration(a.Window) * time.Minute).Unix()
		marks := strings.TrimSuffix(strings.Repeat("?,", len(a.Sources)), ",")
		where := `ip=? AND time>=? AND ban_eligible=1 AND source IN (` + marks + `)`
		args := []any{c.ip, since}
		for _, s := range a.Sources {
			args = append(args, s)
		}
		if a.Scope == "site" {
			where += ` AND site=?`
			args = append(args, c.site)
		}
		// Only a newly eligible request for this policy may trigger evaluation.
		fresh := false
		for _, e := range evs {
			if e.IP != c.ip || a.Scope == "site" && e.Site != c.site || e.Time < since || !banEligible(e) {
				continue
			}
			for _, src := range a.Sources {
				if src == e.Source {
					fresh = true
				}
			}
		}
		if !fresh {
			continue
		}
		var n int64
		if err := sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sec_events WHERE `+where, args...).Scan(&n); err != nil {
			if logf != nil {
				logf("auto-ban count", "err", err)
			}
			continue
		}
		if n < int64(a.Threshold) {
			continue
		}
		var source, rule string
		if err := sv.st.DB.QueryRowContext(ctx, `SELECT source,rule FROM sec_events WHERE `+where+` GROUP BY source,rule ORDER BY COUNT(*) DESC,source,rule LIMIT 1`, args...).Scan(&source, &rule); err != nil {
			continue
		}
		reason := fmt.Sprintf("%d / %dm · %s %s", n, a.Window, source, rule)
		var err error
		if sv.Decide != nil {
			err = sv.Decide(ctx, c.site, c.ip, time.Duration(a.BanMinutes)*time.Minute, reason, source, a.Scope, a.Mode)
		} else if a.Scope == "global" && a.Mode == "enforce" {
			err = sv.Ban(ctx, c.ip, time.Duration(a.BanMinutes)*time.Minute, reason, source)
		}
		if err != nil && logf != nil {
			logf("auto-ban", "ip", c.ip, "site", c.site, "err", err)
		}
	}
}
