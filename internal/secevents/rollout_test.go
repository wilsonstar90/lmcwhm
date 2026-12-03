package secevents

import (
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/logcenter"
	"github.com/wilsonstar90/lmcwhm/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, dir, "")
}
func TestSiteThresholdAndOverride(t *testing.T) {
	sv := testService(t)
	ctx := context.Background()
	cfg := DefaultAutoBan()
	cfg.Enabled = true
	cfg.Threshold = 2
	cfg.Sources = []string{"waf"}
	cfg.Sites["b.test"] = SiteAutoBan{Enabled: true, Mode: "enforce", Threshold: 3, Window: 5, BanMinutes: 20, Sources: []string{"waf"}}
	if _, err := sv.SaveAutoBan(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	decisions := map[string]string{}
	sv.Decide = func(_ context.Context, site, ip string, ttl time.Duration, remark, source, scope, mode string) error {
		if scope != "site" {
			t.Fatal("not site scoped")
		}
		decisions[site] = mode
		return nil
	}
	batch := func(site string, n int) {
		events := []Event{}
		for range n {
			events = append(events, Event{Time: time.Now().Unix(), IP: "192.0.2.1", Site: site, Source: "waf", Rule: "949110", Action: "blocked"})
		}
		if err := sv.store(ctx, events); err != nil {
			t.Fatal(err)
		}
		sv.autoBan(ctx, events, nil)
	}
	batch("a.test", 1)
	batch("b.test", 1)
	if len(decisions) != 0 {
		t.Fatal("combined unrelated websites", decisions)
	}
	batch("a.test", 1)
	if decisions["a.test"] != "observe" || len(decisions) != 1 {
		t.Fatal(decisions)
	}
	batch("b.test", 1)
	if len(decisions) != 1 {
		t.Fatal("ignored site threshold")
	}
	batch("b.test", 1)
	if decisions["b.test"] != "enforce" {
		t.Fatal(decisions)
	}
}
func TestObservationCCIsNotBanEvidence(t *testing.T) {
	e, ok := EdgeEvent(logcenter.Access{Detect: "cc"}, "a.test")
	if !ok || e.Action != "detected" || banEligible(e) {
		t.Fatal("observed CC escalated", e)
	}
}
func TestLegacyAndNewAutoBanDefaults(t *testing.T) {
	sv := testService(t)
	ctx := context.Background()
	a := sv.AutoBanSettings(ctx)
	if a.Scope != "site" || a.Mode != "observe" || a.Enabled {
		t.Fatal(a)
	}
	sv.st.DB.Exec(`INSERT INTO settings(key,value) VALUES('auto_ban','{"enabled":true,"window":5,"threshold":10,"ban_minutes":60,"sources":["waf"]}')`)
	a = sv.AutoBanSettings(ctx)
	if a.Scope != "global" || a.Mode != "enforce" || !a.Enabled {
		t.Fatal("changed legacy policy", a)
	}
}
func TestLogCursorRollsBackWithFailedEvidenceWrite(t *testing.T) {
	sv := testService(t)
	ctx := context.Background()
	sv.Sites = func(context.Context) []string { return []string{"a.com"} }
	if err := os.WriteFile(filepath.Join(sv.LogDir, "a.com.log"), []byte(line(time.Now(), "192.0.2.1", "/", "403:rule-test")), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := sv.st.DB.Exec(`CREATE TRIGGER fail_event BEFORE INSERT ON sec_events BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	sv.Collect(ctx, nil)
	var n int
	sv.st.DB.QueryRow(`SELECT COUNT(*) FROM sec_events_cursor`).Scan(&n)
	if n != 0 {
		t.Fatal("cursor passed unstored evidence")
	}
	sv.st.DB.Exec(`DROP TRIGGER fail_event`)
	sv.Collect(ctx, nil)
	sv.Collect(ctx, nil)
	sv.st.DB.QueryRow(`SELECT COUNT(*) FROM sec_events`).Scan(&n)
	if n != 1 {
		t.Fatal("lost or duplicated evidence", n)
	}
}
