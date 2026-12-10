package webenv

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func httpRule(id, action string) HTTPRule {
	return HTTPRule{ID: id, Revision: 1, Name: id, Enabled: true, Mode: "enforce", Action: action, Status: 403, When: HTTPExpression{Field: "path", Op: "prefix", Values: []string{"/"}}}
}
func TestCustomRulePrecedenceResponsesAndUnknownLists(t *testing.T) {
	a, b := httpRule("first", "block"), httpRule("second", "block")
	a.PageID = 1
	b.PageID = 2
	c := httpRule("skip", "skip")
	c.Skip = []string{"waf", "cc"}
	c.When = HTTPExpression{Not: &HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"named:empty"}}}
	p := HTTPRulePolicy{Rules: []HTTPRule{a, b, c}, Sources: map[string][]string{}}
	e := &Env{Home: t.TempDir(), CustomRules: func() (HTTPRulePolicy, error) { return p, nil }, ErrorPages: func() ErrorPages {
		return ErrorPages{Pages: map[string][]byte{"p1": []byte("one"), "p2": []byte("two")}}
	}}
	files, err := e.edgeFiles([]Site{{Domain: "a.test"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(files["haproxy.cfg"])
	if strings.Index(cfg, "str(403:list)") > strings.Index(cfg, "str(403:custom-firstv1)") || strings.Index(cfg, "str(403:custom-firstv1)") > strings.Index(cfg, "str(403:custom-secondv1)") {
		t.Fatal("custom priority does not follow lists / configured order")
	}
	for _, want := range []string{"del-header X-Lmcwhm-Custom", "cr_skip_0_known !cr_skip_0", "!{ var(txn.cr_done) -m bool }", "set-var(txn.cr_skip_waf)", "set-var(txn.cr_skip_cc)"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if len(strings.TrimSpace(string(files["maps/custom/cr_skip_0_known.lst"]))) != 0 {
		t.Fatal("empty list negation became known")
	}
	ng, err := e.nginxFiles([]Site{{Domain: "a.test"}})
	if err != nil {
		t.Fatal(err)
	}
	vhost := string(ng["conf.d/a.test.conf"])
	for _, want := range []string{"location = /__lmcwhm_rule/firstv1", "error_page 403 =403 /__lmcwhm_err/p1.html", "location = /__lmcwhm_rule/secondv1", "error_page 403 =403 /__lmcwhm_err/p2.html"} {
		if !strings.Contains(vhost, want) {
			t.Fatal(want)
		}
	}
}
func TestCustomRuleRejectsInvalidAndExplosiveExpressions(t *testing.T) {
	base := httpRule("valid", "block")
	for _, mut := range []func(*HTTPRule){
		func(r *HTTPRule) { r.ID = "bad\nconfig" }, func(r *HTTPRule) { r.Status = 200 }, func(r *HTTPRule) { r.Status = 444; r.PageID = 1 },
		func(r *HTTPRule) { r.When.Header = "Bad\r\nHeader"; r.When.Field = "header" },
		func(r *HTTPRule) { r.When = HTTPExpression{All: []HTTPExpression{}} },
		func(r *HTTPRule) { r.Action = "redirect"; r.Status = 302; r.Redirect = "https://a.test/$host" },
		func(r *HTTPRule) { r.Action = "skip"; r.Skip = []string{"authentication"} },
	} {
		r := base
		mut(&r)
		if err := ValidateHTTPRuleset(HTTPRuleset{Rules: []HTTPRule{r}}); err == nil {
			t.Fatalf("accepted invalid: %+v", r)
		}
	}
	r := base
	leaf := base.When
	children := []HTTPExpression{}
	for i := 0; i < 7; i++ {
		children = append(children, HTTPExpression{Any: []HTTPExpression{leaf, leaf}})
	}
	r.When = HTTPExpression{All: children}
	if err := CheckHTTPRulePolicy(HTTPRulePolicy{Rules: []HTTPRule{r}}); err == nil {
		t.Fatal("exponential expansion accepted")
	}
}

func TestCustomRegexAndRuntimeSnapshotSafety(t *testing.T) {
	for _, v := range []string{"(a+)+$", "(a|aa)+$", "(a*)*"} {
		if boundedCustomRegex(v) {
			t.Fatal("unsafe repeated regex", v)
		}
	}
	if !boundedCustomRegex(`^/api/[a-z]+$`) {
		t.Fatal("bounded ordinary regex rejected")
	}
	e := &Env{Home: t.TempDir()}
	path := filepath.Join(e.EdgeDir(), "maps/custom/cr_list_0.lst")
	os.MkdirAll(filepath.Dir(e.adminSock()), 0700)
	os.WriteFile(e.adminSock(), nil, 0600)
	before := map[string][]byte{path: []byte("203.0.113.1\n")}
	after := map[string][]byte{path: []byte("198.51.100.1\n")}
	if synced, err := e.syncRuntimeMaps(context.Background(), before, after); synced || err != nil {
		t.Fatalf("dependent custom ACLs published separately: %v %v", synced, err)
	}
}

func TestURIAndCookieValidation(t *testing.T) {
	r := httpRule("cookie", "block")
	for _, expr := range []HTTPExpression{
		{Field: "cookie", CookieName: "__Host-session", Op: "exists"},
		{Field: "cookie", CookieName: "wordpress_logged_in_hash", Op: "equals", Values: []string{""}},
		{Field: "uri", Op: "equals", Values: []string{"/cart/?a=1&b=2"}},
		{Field: "uri_full", Op: "prefix", Values: []string{"https://a.test/cart/"}},
	} {
		r.When = expr
		if err := ValidateHTTPRuleset(HTTPRuleset{Rules: []HTTPRule{r}}); err != nil {
			t.Fatalf("valid condition rejected: %+v %v", expr, err)
		}
	}
	for _, expr := range []HTTPExpression{
		{Field: "cookie", CookieName: "bad) -m found", Op: "exists"},
		{Field: "cookie", CookieName: "", Op: "exists"},
		{Field: "cookie", CookieName: "session", Op: "exists", Values: []string{"unexpected"}},
		{Field: "path", CookieName: "session", Op: "equals", Values: []string{"/"}},
		{Field: "header", Header: "Cookie", Op: "exists"},
	} {
		r.When = expr
		if err := ValidateHTTPRuleset(HTTPRuleset{Rules: []HTTPRule{r}}); err == nil {
			t.Fatalf("invalid condition accepted: %+v", expr)
		}
	}
}

func TestDirectNegativeOperatorsKeepUnknownSourceGuard(t *testing.T) {
	rule := httpRule("negative", "block")
	rule.When = HTTPExpression{Field: "ip_list", Op: "in", Negate: true, Values: []string{"country:HK", "named:empty"}}
	out, err := compileCustom(t.TempDir(), HTTPRulePolicy{Rules: []HTTPRule{rule}, Sources: map[string][]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Config, "cr_negative_0_known !cr_negative_0") || !strings.Contains(out.Config, "cr_negative_1_known !cr_negative_1") {
		t.Fatal("direct NOT IN dropped per-source known guards")
	}
	for name, body := range out.Files {
		if strings.HasSuffix(name, "_known.lst") && len(strings.TrimSpace(string(body))) > 0 {
			t.Fatal("unknown membership became globally known")
		}
	}
	rule.When = HTTPExpression{Field: "uri", Op: "regex", ValueSyntax: "cloudflare", Values: []string{`r"^/api/\d+\.php$"`}}
	if err = ValidateHTTPRuleset(HTTPRuleset{Rules: []HTTPRule{rule}}); err != nil {
		t.Fatal(err)
	}
}
