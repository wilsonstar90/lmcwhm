package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/wilsonstar90/lmcwhm/internal/auth"
	"github.com/wilsonstar90/lmcwhm/internal/customrules"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

func TestCustomRulesPermissionAndVersionedAPI(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	for _, tc := range []struct {
		user    auth.User
		allowed bool
	}{
		{auth.User{IsAdmin: true}, true}, {auth.User{Perms: []string{"security"}}, true}, {auth.User{Perms: []string{"security"}, Sites: []int64{1}}, false}, {auth.User{Perms: []string{"website"}}, false},
	} {
		for _, method := range []string{"GET", "POST", "PUT"} {
			r := httptest.NewRequest(method, "/api/v1/customrules", nil)
			if got := allowed(tc.user, r); got != tc.allowed {
				t.Fatalf("custom rules permission: %+v %s=%v", tc.user, method, got)
			}
		}
	}
	set, _ := e.srv.CustomRules.Load(ctx)
	version := customrules.Version(set)
	rule := webenv.HTTPRule{ID: "rule", Name: "Rule", Mode: "observe", Enabled: true, Action: "log", When: webenv.HTTPExpression{Field: "path", Op: "prefix", Values: []string{"/"}}}
	set.Rules = append(set.Rules, rule)
	e.do("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "password123"}, nil)
	var csrf string
	_, me := e.do("GET", "/api/v1/auth/me", nil, nil)
	csrf, _ = me["csrf"].(string)
	headers := map[string]string{"X-CSRF-Token": csrf}
	r, preview := e.do("POST", "/api/v1/customrules/preview", map[string]any{"ruleset": set, "version": version}, headers)
	if r.StatusCode != 200 || preview["applied"] != false {
		t.Fatalf("preview: %d %+v", r.StatusCode, preview)
	}
	unchanged, _ := e.srv.CustomRules.Load(ctx)
	if len(unchanged.Rules) != 0 {
		t.Fatal("preview wrote rules")
	}
	r, _ = e.do("PUT", "/api/v1/customrules", map[string]any{"ruleset": set, "version": version}, headers)
	if r.StatusCode != 400 {
		t.Fatal("unreviewed write accepted", r.StatusCode)
	}
	tampered := set
	tampered.Rules = append([]webenv.HTTPRule{}, set.Rules...)
	tampered.Rules[0].Action = "pass"
	r, _ = e.do("PUT", "/api/v1/customrules", map[string]any{"ruleset": tampered, "version": version, "review_token": preview["review_token"]}, headers)
	if r.StatusCode != 400 {
		t.Fatal("changed preview content accepted", r.StatusCode)
	}
	r, saved := e.do("PUT", "/api/v1/customrules", map[string]any{"ruleset": set, "version": version, "review_token": preview["review_token"]}, headers)
	if r.StatusCode != 200 || saved["applied"] != false || saved["saved"] != true {
		t.Fatalf("save: %d %+v", r.StatusCode, saved)
	}
	r, _ = e.do("PUT", "/api/v1/customrules", map[string]any{"ruleset": set, "version": version, "review_token": preview["review_token"]}, headers)
	if r.StatusCode != 409 {
		t.Fatal("stale version accepted", r.StatusCode)
	}
	r, _ = e.do("PUT", "/api/v1/customrules", map[string]any{"ruleset": set}, headers)
	if r.StatusCode != 428 {
		t.Fatal("unversioned write accepted", r.StatusCode)
	}
	r, history := e.do("GET", "/api/v1/customrules/history", nil, nil)
	b, _ := json.Marshal(history)
	if r.StatusCode != 200 || len(b) == 0 {
		t.Fatal(history)
	}
}
