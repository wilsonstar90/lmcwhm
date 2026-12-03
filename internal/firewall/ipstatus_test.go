package firewall

import (
	"context"
	"testing"
	"time"
)

func TestAddressStatusPrecedenceAndSources(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	if err := sv.saveConfig(ctx, Config{Enabled: true, Policy: "accept"}); err != nil {
		t.Fatal(err)
	}
	insert := func(ip, list, source string, expires int64) {
		t.Helper()
		_, err := sv.st.DB.Exec(`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES(?,?,?,'synthetic policy',?,0)`, ip, list, source, expires)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("198.51.100.0/24", "allow", "manual", 0)
	insert("198.51.100.9", "block", "manual", 0)
	insert("198.51.100.0/25", "block", "feed:test-feed", 0)
	insert("192.0.2.0/24", "trust", "feed:cloudflare4", 0)
	insert("192.0.2.8", "block", "crowdsec", 0)
	insert("192.0.2.9", "block", "manual", 0)
	insert("2001:db8::/32", "block", "crowdsec", 0)
	insert("2001:db8::1", "allow", "manual", 0)
	insert("203.0.113.2", "block", "crowdsec", time.Now().Add(-time.Second).Unix())
	ips := []string{"198.51.100.9", "198.51.100.20", "192.0.2.8", "192.0.2.9", "2001:db8::1", "2001:db8::2", "203.0.113.2", "203.0.113.250", "203.0.113.42", "::ffff:198.51.100.20"}
	got, err := sv.AddressStatuses(ctx, ips)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"198.51.100.9": "allow", "198.51.100.20": "allow", "192.0.2.8": "allow", "192.0.2.9": "block", "2001:db8::1": "allow", "2001:db8::2": "block", "203.0.113.2": "none", "203.0.113.250": "allow", "203.0.113.42": "none", "::ffff:198.51.100.20": "allow"}
	for ip, status := range want {
		if got[ip].Status != status || !got[ip].FirewallEnabled {
			t.Errorf("%s: %#v; want %s", ip, got[ip], status)
		}
	}
	trust := got["192.0.2.8"]
	if trust.Reason != "trust" {
		t.Fatalf("trusted decision: %#v", trust)
	}
	foundTrust, foundSuppressed := false, false
	for _, match := range trust.Matches {
		if match.Source == "feed:cloudflare4" && match.Effective && match.SourceName != "feed:cloudflare4" {
			foundTrust = true
		}
		if match.Source == "crowdsec" && !match.Effective {
			foundSuppressed = true
		}
	}
	if !foundTrust || !foundSuppressed {
		t.Fatalf("source and overridden match: %#v", trust)
	}
	if len(got["203.0.113.2"].Matches) != 0 {
		t.Fatalf("expired entry leaked: %#v", got["203.0.113.2"])
	}
}
