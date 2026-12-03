package cfdns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompileUnifiedConditionalPolicy(t *testing.T) {
	rules, err := CompileUnifiedPolicy([]string{"192.0.2.1"}, []string{"192.0.2.0/24"}, []UAPattern{{"contains", "GoodBot"}, {"prefix", "Agent/"}, {"regex", `^Crawler/[0-9]+$`}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"ip.src in {192.0.2.0/24}", `lower(http.user_agent) contains "goodbot"`, `starts_with(lower(http.user_agent), "agent/")`, `http.user_agent matches "(?i)^Crawler/[0-9]+$"`} {
		if !strings.Contains(rules[0].Expression, s) || !strings.Contains(rules[1].Expression, s) {
			t.Fatal(s, rules)
		}
	}
	if rules[0].Action != "skip" || rules[1].Action != "block" || !strings.Contains(rules[1].Expression, "and not") {
		t.Fatal(rules)
	}
	if _, err := CompileUnifiedPolicy(nil, nil, []UAPattern{{"contains", strings.Repeat("a", 4096)}}); err == nil {
		t.Fatal("silently truncated policy")
	}
	if _, err := CompileUnifiedPolicy([]string{"invalid"}, nil, nil); err == nil {
		t.Fatal("invalid IP compiled")
	}
}

func TestUnifiedSyncPreservesForeignRulesAndSafeLegacyHandoff(t *testing.T) {
	for _, mismatch := range []bool{false, true} {
		t.Run(fmt.Sprint(mismatch), func(t *testing.T) {
			want, _ := CompileUnifiedPolicy([]string{"192.0.2.1"}, nil, []UAPattern{{"contains", "GoodBot"}})
			foreign := PolicyRule{ID: "foreign", Ref: "foreign", Action: "block", Expression: "false", Enabled: true}
			state := PolicyRuleset{ID: "set", Rules: []PolicyRule{foreign}}
			legacy := true
			legacyRemoved := false
			writes := 0
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reply := func(v any) { b, _ := json.Marshal(v); fmt.Fprintf(w, `{"success":true,"result":%s}`, b) }
				switch {
				case strings.Contains(r.URL.Path, "access_rules"):
					if r.Method == "DELETE" {
						if len(state.Rules) != 3 {
							t.Error("legacy removed before replacement")
						}
						legacy = false
						legacyRemoved = true
						reply(map[string]any{})
						return
					}
					xs := []AccessRule{}
					if legacy {
						x := AccessRule{ID: "legacy", Notes: AccessNote, Mode: "block"}
						x.Configuration.Target = "ip"
						x.Configuration.Value = "192.0.2.1"
						xs = append(xs, x)
					}
					reply(xs)
				case r.Method == "GET":
					out := state
					if mismatch && writes > 0 {
						out.Rules = append([]PolicyRule{}, state.Rules...)
						out.Rules[0].Expression = "false"
					}
					reply(out)
				case r.Method == "POST" || r.Method == "PATCH":
					writes++
					var rule PolicyRule
					if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
						t.Error(err)
					}
					if rule.Position["before"] != "" {
						t.Error("rule not ordered first")
					}
					rule.Position = nil
					rule.ID = rule.Ref
					kept := []PolicyRule{}
					for _, x := range state.Rules {
						if x.Ref != rule.Ref {
							kept = append(kept, x)
						}
					}
					state.Rules = append([]PolicyRule{rule}, kept...)
					reply(state)
				default:
					t.Error("unexpected method", r.Method)
					w.WriteHeader(500)
				}
			}))
			defer ts.Close()
			old := BaseURL
			BaseURL = ts.URL
			defer func() { BaseURL = old }()
			err := New("synthetic").SyncUnifiedPolicy(context.Background(), "zone", want)
			if mismatch {
				if err == nil || legacyRemoved {
					t.Fatal("failed readback removed protection", err, legacyRemoved)
				}
			} else {
				if err != nil || !legacyRemoved {
					t.Fatal(err, legacyRemoved)
				}
				if err := verifyUnified(state, want); err != nil {
					t.Fatal(err)
				}
				before := writes
				if err := New("synthetic").SyncUnifiedPolicy(context.Background(), "zone", want); err != nil || writes != before {
					t.Fatal("unchanged sync wrote rules", err, writes)
				}
			}
			if len(state.Rules) != 3 || !ruleEqual(state.Rules[2], foreign) {
				t.Fatal("foreign rule altered")
			}
		})
	}
}

func TestUnifiedReadOnlyAndPermissionFailure(t *testing.T) {
	want, _ := CompileUnifiedPolicy([]string{"192.0.2.1"}, nil, nil)
	status := 200
	writes := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes++
		}
		w.WriteHeader(status)
		if status != 200 {
			fmt.Fprint(w, `{"success":false,"errors":[{"code":10000,"message":"not authorized"}]}`)
			return
		}
		b, _ := json.Marshal(PolicyRuleset{ID: "s", Rules: want})
		fmt.Fprintf(w, `{"success":true,"result":%s}`, b)
	}))
	defer ts.Close()
	old := BaseURL
	BaseURL = ts.URL
	defer func() { BaseURL = old }()
	c := New("synthetic")
	if err := c.VerifyUnifiedPolicy(context.Background(), "z", want); err != nil || writes != 0 {
		t.Fatal(err, writes)
	}
	status = 403
	if err := c.SyncUnifiedPolicy(context.Background(), "z", want); err == nil || writes != 0 {
		t.Fatal("permission failure attempted write", err, writes)
	}
}
