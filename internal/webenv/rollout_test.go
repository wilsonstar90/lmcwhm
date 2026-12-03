package webenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestObservationAndSiteBanRendering(t *testing.T) {
	e := &Env{Home: t.TempDir(), Protection: func() Protection {
		return Protection{Sites: map[string]SiteProtect{"a.test": {On: true, Observe: true}, "b.test": {On: true}}}
	}, WAF: func() WAFSettings { return WAFSettings{Enabled: true} }, SiteBans: func() (map[string]string, error) { return map[string]string{"192.0.2.1|a.test": "1"}, nil }}
	sites := []Site{{Domain: "a.test", Aliases: []string{"www.a.test", "*.a.test"}}, {Domain: "b.test"}}
	f, err := e.edgeFiles(sites, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(f["maps/site_bans.map"]) != "192.0.2.1|a.test 1\n" || !strings.Contains(string(f["maps/security_site_exact.map"]), "www.a.test a.test") {
		t.Fatal("canonical site map lost", f["maps/security_site_exact.map"])
	}
	cfg := string(f["haproxy.cfg"])
	snapshot := strings.Index(cfg, "set-var(txn.enforced_block)")
	siteban := strings.Index(cfg, "site_bans.map")
	observe := strings.Index(cfg, "unset-var(txn.block)")
	if !(siteban < snapshot && snapshot < observe) || !strings.Contains(cfg, "unset-var(txn.block) if !{ var(txn.enforced_block) -m found } { var(txn.prot) -m sub ,observe, }") {
		t.Fatal("observation could clear IP decisions")
	}
	ng, err := e.nginxFiles(sites)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ng["conf.d/a.test.conf"]), "SecRuleEngine DetectionOnly") || strings.Contains(string(ng["conf.d/b.test.conf"]), "SecRuleEngine DetectionOnly") {
		t.Fatal("WAF observation leaked between sites")
	}
	e.SiteBans = func() (map[string]string, error) { return nil, errors.New("synthetic read error") }
	if _, err := e.edgeFiles(sites, nil); err == nil {
		t.Fatal("failed read cleared site bans")
	}
}
func TestSiteMapStageFailurePreservesDiskAndActiveVersion(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	e := &Env{Home: home}
	if err := e.SetSiteBans(context.Background(), map[string]string{"192.0.2.1|a.test": "1"}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(e.adminSock()), 0755)
	commands := fakeHAProxy(t, e.adminSock())
	if err := e.SetSiteBans(context.Background(), map[string]string{"bogus": "1"}); err == nil {
		t.Fatal("accepted failed stage")
	}
	path := filepath.Join(e.EdgeDir(), "maps", "site_bans.map")
	if commands.Contains("commit map @7 " + path) {
		t.Fatal("committed rejected map")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "192.0.2.1|a.test 1\n" {
		t.Fatal("disk advanced without runtime acknowledgement")
	}
	if err := e.SetSiteBans(context.Background(), map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if !commands.Contains("commit map @7 " + path) {
		t.Fatal("empty map failed to remove expired bans")
	}
}
