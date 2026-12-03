package firewall

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/wilsonstar90/lmcwhm/internal/cfdns"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUnifiedHTTPWhitelistPrecedence(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	for _, x := range []struct{ ip, list string }{{"198.51.100.0/24", "allow"}, {"198.51.100.8", "block"}, {"192.0.2.0/24", "block"}} {
		if _, err := sv.AddIP(ctx, x.ip, x.list, 0, "manual", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sv.SavePattern(ctx, Pattern{Kind: "ua", List: "allow", Match: "prefix", Value: "TrustedBot/", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ip, ua  string
		blocked bool
	}{{"198.51.100.8", "ordinary", false}, {"192.0.2.8", "ordinary", true}, {"192.0.2.8", "trustedbot/1", false}, {"192.0.2.8", "Other TrustedBot/1", true}} {
		got, err := sv.HTTPBlocked(ctx, tc.ip, tc.ua)
		if err != nil || got != tc.blocked {
			t.Fatalf("%+v: %v %v", tc, got, err)
		}
	}
	for _, scope := range []string{"autoban", "web", "waf"} {
		if !sv.Exempt(ctx, "198.51.100.8", scope) {
			t.Fatal("manual allow not global", scope)
		}
	}
	if err := sv.Decide(ctx, "", "198.51.100.8", time.Hour, "test", "waf", "global", "enforce"); err != ErrAllowed {
		t.Fatal(err)
	}
}

func TestHTTPDeferralNeverAppliesToForwardedServices(t *testing.T) {
	sv, _ := newSvc(t)
	sv.PanelPort = func() int { return 8443 }
	rules, err := sv.Ruleset(context.Background(), Config{Enabled: true, Policy: "drop"})
	if err != nil {
		t.Fatal(err)
	}
	input, forward, ok := strings.Cut(rules, "chain forward")
	if !ok {
		t.Fatal("forward chain missing")
	}
	if !strings.Contains(input, "meta l4proto tcp tcp dport != { 80, 443, 8443 } ip saddr @mblock4 counter drop") {
		t.Fatal("HTTP not deferred")
	}
	if !strings.Contains(input, "meta l4proto != tcp ip saddr @mblock4 counter drop") {
		t.Fatal("non-TCP escaped block")
	}
	if strings.Contains(forward, "proto-dst !=") || !strings.Contains(forward, "ip saddr @mblock4 counter drop") {
		t.Fatal("forwarded service inherited HTTP bypass")
	}
}

func TestDecisionHistorySurvivesRemovalAndExpiry(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	if err := sv.Decide(ctx, "", "192.0.2.8", time.Hour, "evidence", "waf", "global", "observe"); err != nil {
		t.Fatal(err)
	}
	if err := sv.Decide(ctx, "", "192.0.2.8", time.Hour, "again", "waf", "global", "observe"); err != nil {
		t.Fatal(err)
	}
	ds, _ := sv.AutoDecisions(ctx)
	if len(ds) != 1 {
		t.Fatal(ds)
	}
	if err := sv.DeleteDecision(ctx, ds[0].ID); err != nil {
		t.Fatal(err)
	}
	history, err := sv.History(ctx, "192.0.2.8", 0)
	if err != nil || len(history) != 3 {
		t.Fatal(history, err)
	}
	for i, event := range []string{"revoked", "matched", "created"} {
		if history[i].Event != event {
			t.Fatal(history)
		}
	}
	if err := sv.Decide(ctx, "", "192.0.2.9", time.Hour, "evidence", "waf", "global", "observe"); err != nil {
		t.Fatal(err)
	}
	sv.expirePolicy(ctx, time.Now().Add(2*time.Hour).Unix())
	history, err = sv.History(ctx, "192.0.2.9", 0)
	if err != nil || len(history) != 2 || history[0].Event != "expired" {
		t.Fatal(history, err)
	}
}

func TestRemoteReadOnlyReportsEachZone(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	cfg, _ := sv.Config(ctx)
	cfg.CFSync = true
	if err := sv.saveConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	want, _ := cfdns.CompileUnifiedPolicy(nil, nil, nil)
	writes := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes++
		}
		var result any
		switch {
		case r.URL.Path == "/zones":
			result = []map[string]string{{"id": "a", "name": "a.test"}, {"id": "b", "name": "b.test"}}
		case strings.Contains(r.URL.Path, "access_rules"):
			result = []any{}
		case strings.Contains(r.URL.Path, "/zones/a/"):
			result = cfdns.PolicyRuleset{ID: "a", Rules: want}
		default:
			result = cfdns.PolicyRuleset{ID: "b", Rules: []cfdns.PolicyRule{}}
		}
		b, _ := json.Marshal(result)
		fmt.Fprintf(w, `{"success":true,"result":%s}`, b)
	}))
	defer ts.Close()
	old := cfdns.BaseURL
	cfdns.BaseURL = ts.URL
	defer func() { cfdns.BaseURL = old }()
	rep := sv.VerifyRemote(ctx, "synthetic")
	if writes != 0 || !rep.ReadOnly || rep.Verified || len(rep.Targets) != 2 {
		t.Fatal(rep, writes)
	}
	if rep.Targets[0].State != "applied" || rep.Targets[0].Desired != rep.Targets[0].Actual || rep.Targets[1].State != "error" {
		t.Fatal(rep)
	}
	if sv.ApplyStates()["cloud"].State != "error" {
		t.Fatal("partial cloud success acknowledged")
	}
}
