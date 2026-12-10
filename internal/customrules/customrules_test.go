package customrules

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/errpages"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/secrets"
	"github.com/wilsonstar90/lmcwhm/internal/store"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

func testService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	st, e := store.Open(filepath.Join(dir, "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { st.Close() })
	box, e := secrets.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	return New(st, firewall.New(st, box, nil), nil)
}
func testRule(id string) webenv.HTTPRule {
	return webenv.HTTPRule{ID: id, Name: id, Enabled: true, Mode: "observe", Action: "block", Status: 403, When: webenv.HTTPExpression{Field: "path", Op: "prefix", Values: []string{"/admin"}}}
}
func TestVersionedRulesAndHistory(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	initial, e := s.Load(ctx)
	if e != nil {
		t.Fatal(e)
	}
	set := webenv.HTTPRuleset{Rules: []webenv.HTTPRule{testRule("first"), testRule("second")}, Lists: []webenv.HTTPIPList{}}
	saved, e := s.Save(ctx, set, Version(initial))
	if e != nil {
		t.Fatal(e)
	}
	if saved.Rules[0].Sites == nil || saved.Lists == nil {
		t.Fatal("null collections escaped the ruleset API")
	}
	if saved.Rules[0].Revision != 1 {
		t.Fatal(saved)
	}
	if _, e = s.Save(ctx, set, Version(initial)); !errors.Is(e, ErrChanged) {
		t.Fatalf("lost optimistic lock: %v", e)
	}
	if _, e = s.Save(ctx, set, ""); !errors.Is(e, ErrVersion) {
		t.Fatal(e)
	}
	v := Version(saved)
	saved.Rules[0].Mode = "enforce"
	changed, e := s.Save(ctx, saved, v)
	if e != nil {
		t.Fatal(e)
	}
	if changed.Rules[0].Revision != 2 || changed.Rules[1].Revision != 1 {
		t.Fatal(changed)
	}
	if e = s.Restore(ctx, initial, v); !errors.Is(e, ErrChanged) {
		t.Fatalf("rollback overwrote newer draft: %v", e)
	}
	history, e := s.History(ctx)
	if e != nil || len(history) != 2 {
		t.Fatalf("history: %v %+v", e, history)
	}
}
func TestNamedListSourcesAndPageReferences(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	pages, e := errpages.New(s.Store).Pages(ctx)
	if e != nil {
		t.Fatal(e)
	}
	set := empty()
	set.Lists = []webenv.HTTPIPList{{ID: "partners", Name: "Partners", IPs: []string{"203.0.113.0/24", "2001:db8::/32"}}}
	r := testRule("limited")
	r.PageID = pages[0].ID
	r.When = webenv.HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"named:partners"}}
	set.Rules = []webenv.HTTPRule{r}
	saved, e := s.Save(ctx, set, Version(empty()))
	if e != nil {
		t.Fatal(e)
	}
	_, values, e := s.Sources(ctx, saved)
	if e != nil || len(values["named:partners"]) != 2 {
		t.Fatalf("sources: %+v %v", values, e)
	}
	var n int
	if e = s.Store.DB.QueryRow("SELECT count(*) FROM fw_ips").Scan(&n); e != nil || n != 0 {
		t.Fatalf("rule-only list modified firewall: %d %v", n, e)
	}
	saved.Lists = nil
	if _, e = s.Save(ctx, saved, Version(saved)); !errors.Is(e, ErrReference) {
		t.Fatalf("dangling list allowed: %v", e)
	}
	p, e := errpages.New(s.Store).SavePage(ctx, errpages.Page{Name: "Custom", HTML: "<h1>custom</h1>"})
	if e != nil {
		t.Fatal(e)
	}
	current, _ := s.Load(ctx)
	v := Version(current)
	current.Rules[0].PageID = p.ID
	if _, e = s.Save(ctx, current, v); e != nil {
		t.Fatal(e)
	}
	if e = errpages.New(s.Store).DeletePage(ctx, p.ID); !errors.Is(e, errpages.ErrInUse) {
		t.Fatalf("deleted referenced page: %v", e)
	}
	if _, e = s.Store.DB.Exec("DELETE FROM error_pages WHERE id=?", p.ID); e == nil {
		t.Fatal("database dependency did not protect page during concurrent deletion")
	}
}
func TestSourceExpirationAndUnknownNegation(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	for _, expiry := range []int64{time.Now().Add(time.Hour).Unix(), time.Now().Add(-time.Hour).Unix()} {
		_, e := s.Store.DB.Exec("INSERT INTO fw_ips(ip,list,source,created_at,expires_at) VALUES(?,'block','crowdsec',0,?)", map[bool]string{true: "203.0.113.1", false: "203.0.113.2"}[expiry > time.Now().Unix()], expiry)
		if e != nil {
			t.Fatal(e)
		}
	}
	_, values, e := s.Sources(ctx, empty())
	if e != nil || len(values["crowdsec"]) != 1 {
		t.Fatalf("expired membership: %+v %v", values, e)
	}
	set := empty()
	r := testRule("negation")
	leaf := webenv.HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"feed:googlebot"}}
	r.When = webenv.HTTPExpression{Not: &leaf}
	set.Rules = []webenv.HTTPRule{r}
	if e = s.Validate(ctx, set); e != nil {
		t.Fatal(e)
	}
}

func TestProviderIDCAndCountryCatalogue(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	sources, _, err := s.Sources(ctx, empty())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]webenv.HTTPSource{}
	for _, source := range sources {
		byID[source.ID] = source
	}
	for id, group := range map[string]string{"feed:googlebot": "crawler", "feed:gptbot": "crawler", "feed:claudebot": "crawler", "idc:16509": "idc", "country:HK": "country", "country:MO": "country", "country:TW": "country"} {
		if byID[id].Group != group {
			t.Fatalf("missing grouped source %s: %+v", id, byID[id])
		}
	}
	if byID["country:HK"].Available || byID["idc:16509"].Available {
		t.Fatal("missing local GeoIP/ASN data reported as available")
	}
	set := empty()
	r := testRule("geo")
	r.When = webenv.HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"feed:googlebot", "idc:16509", "country:HK"}}
	set.Rules = []webenv.HTTPRule{r}
	if err = s.Validate(ctx, set); err != nil {
		t.Fatal(err)
	}
	_, err = s.Store.DB.Exec("INSERT INTO settings(key,value) VALUES('protect',?)", `{"idc":[{"number":64512,"name":"Synthetic IDC"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	sources, _, err = s.Sources(ctx, set)
	if err != nil {
		t.Fatal(err)
	}
	byID = map[string]webenv.HTTPSource{}
	for _, source := range sources {
		byID[source.ID] = source
	}
	if byID["idc:64512"].Name != "Synthetic IDC" || byID["idc:16509"].ID == "" {
		t.Fatal("configured or previously selected IDC was lost", byID["idc:64512"], byID["idc:16509"])
	}
	r.When.Values = []string{"country:ZZ"}
	set.Rules = []webenv.HTTPRule{r}
	if err = s.Validate(ctx, set); err == nil {
		t.Fatal("invalid country source accepted")
	}
}
