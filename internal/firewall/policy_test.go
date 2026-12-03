package firewall

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestSiteDecisionIsolationAndLifetime(t *testing.T) {
	sv, path := newSvc(t)
	ctx := context.Background()
	for _, d := range []string{"a.test", "b.test"} {
		if _, err := sv.st.DB.Exec(`INSERT INTO sites(domain,type,root,created_at,updated_at) VALUES(?,'static','/unused',0,0)`, d); err != nil {
			t.Fatal(err)
		}
	}
	notifications := 0
	sv.OnWAFBlock = func(_ context.Context, x IP) {
		notifications++
		if x.Site != "a.test" || x.Scope != "site" {
			t.Fatalf("missing scope: %+v", x)
		}
	}
	if err := sv.Decide(ctx, "a.test", "192.0.2.1", time.Hour, "evidence", "waf", "site", "observe"); err != nil {
		t.Fatal(err)
	}
	m, _ := sv.SiteBanMap(ctx)
	if len(m) != 0 {
		t.Fatal("observation enforced", m)
	}
	if err := sv.Decide(ctx, "a.test", "192.0.2.1", time.Hour, "evidence", "waf", "site", "enforce"); err != nil {
		t.Fatal(err)
	}
	first, _ := sv.AutoDecisions(ctx)
	if err := sv.Decide(ctx, "a.test", "192.0.2.1", 24*time.Hour, "repeat", "waf", "site", "enforce"); err != nil {
		t.Fatal(err)
	}
	last, _ := sv.AutoDecisions(ctx)
	if len(first) != 2 || len(last) != 2 || first[0].ExpiresAt != last[0].ExpiresAt || notifications != 1 {
		t.Fatalf("renewal or duplicate alert: %+v %+v notices=%d", first, last, notifications)
	}
	m, _ = sv.SiteBanMap(ctx)
	if len(m) != 1 || m["192.0.2.1|a.test"] != "1" {
		t.Fatal("site scope lost", m)
	}
	var n int
	sv.st.DB.QueryRow(`SELECT COUNT(*) FROM fw_ips`).Scan(&n)
	if n != 0 {
		t.Fatal("site decision leaked to kernel memberships")
	}
	if b, _ := os.ReadFile(path); len(b) > 0 {
		t.Fatal("site decision invoked nft")
	}
	sv.expirePolicy(ctx, time.Now().Add(2*time.Hour).Unix())
	var released int
	sv.st.DB.QueryRow(`SELECT COUNT(*) FROM fw_auto_decisions WHERE released=1`).Scan(&released)
	if released != 2 {
		t.Fatal("expiry not reconciled", released)
	}
	_, total, err := sv.DecisionPage(ctx, 50, 0)
	if err != nil || total != 2 {
		t.Fatal("decision review history lost", total, err)
	}
}
func TestScopedExemptionDoesNotOpenPorts(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	x, err := sv.SaveExemption(ctx, Exemption{IP: "192.0.2.0/24", Scope: "autoban"})
	if err != nil {
		t.Fatal(err)
	}
	if !sv.Exempt(ctx, "192.0.2.2", "autoban") || sv.Exempt(ctx, "192.0.2.2", "waf") || sv.Allowed(ctx, "192.0.2.2") {
		t.Fatal("scope widened")
	}
	if err := sv.Decide(ctx, "", "192.0.2.2", time.Hour, "", "waf", "global", "enforce"); !errors.Is(err, ErrAllowed) {
		t.Fatal(err)
	}
	if err := sv.DeleteExemption(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if sv.Exempt(ctx, "192.0.2.2", "autoban") {
		t.Fatal("exemption retained")
	}
	for _, bad := range []Exemption{{IP: "192.0.2.1", Scope: "all"}, {IP: "bad", Scope: "web"}, {IP: "192.0.2.1", Scope: "waf", ExpiresAt: 1}} {
		if _, err := sv.SaveExemption(ctx, bad); err == nil {
			t.Fatal("accepted invalid exemption", bad)
		}
	}
}
func TestApplyAcknowledgementCannotHideNewerChange(t *testing.T) {
	sv, _ := newSvc(t)
	first := sv.MarkPending("edge")
	second := sv.MarkPending("edge")
	sv.RecordApply("edge", first, true, nil)
	if s := sv.ApplyStates()["edge"]; s.State != "pending" || s.Applied != 0 {
		t.Fatal(s)
	}
	sv.RecordApply("edge", second, true, errors.New("synthetic rejection"))
	if s := sv.ApplyStates()["edge"]; s.State != "error" || s.Applied != 0 {
		t.Fatal(s)
	}
	sv.RecordApply("edge", second, false, nil)
	if sv.ApplyStates()["edge"].State != "inactive" {
		t.Fatal("inactive acknowledged")
	}
	sv.RecordApply("edge", second, true, nil)
	if s := sv.ApplyStates()["edge"]; s.State != "applied" || s.Applied != second {
		t.Fatal(s)
	}
}
