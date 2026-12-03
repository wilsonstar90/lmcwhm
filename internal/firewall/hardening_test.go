package firewall

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAutoBanKeepsExistingSourceAndExpiry(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	first, err := sv.AddIP(ctx, "192.0.2.5", "block", 12*time.Hour, "feed:test", "original")
	if err != nil {
		t.Fatal(err)
	}
	for _, ttl := range []time.Duration{time.Hour, 24 * time.Hour} {
		if _, err := sv.AddWAFBan(ctx, first.IP, ttl, "new"); !errors.Is(err, ErrAlreadyBlocked) {
			t.Fatal(err)
		}
	}
	ips, err := sv.IPs(ctx, "block")
	if err != nil || len(ips) != 1 || ips[0].Source != first.Source || ips[0].ExpiresAt != first.ExpiresAt || ips[0].Remark != first.Remark {
		t.Fatalf("changed existing block: %+v %v", ips, err)
	}
}
func TestKernelBanFailureDoesNotNotifySuccess(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	if _, _, err := sv.Update(ctx, func(c *Config) { c.Enabled = true; c.Policy = "accept" }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sv.nft, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	notified := false
	sv.OnWAFBlock = func(context.Context, IP) { notified = true }
	if _, err := sv.AddWAFBan(ctx, "192.0.2.6", time.Hour, ""); err == nil {
		t.Fatal("reported success")
	}
	if !sv.needsApply.Load() {
		t.Fatal("failed desired state was not marked for retry")
	}
	if err := os.WriteFile(sv.nft, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := sv.applyBans(ctx); err != nil || sv.needsApply.Load() {
		t.Fatalf("reconciliation failed: %v", err)
	}
	if notified {
		t.Fatal("notified despite failed apply")
	}
}

func TestMembershipsSurviveIndependentRefreshAndDelete(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	for _, src := range []string{"feed:a", "feed:b"} {
		if err := sv.replaceFeed(ctx, "block", src, "", []string{"192.0.2.10"}, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	manual, err := sv.AddIP(ctx, "192.0.2.10", "block", 0, "manual", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sv.replaceFeed(ctx, "block", "feed:a", "", nil, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := sv.DeleteIP(ctx, manual.ID); err != nil {
		t.Fatal(err)
	}
	ips, err := sv.IPs(ctx, "block")
	if err != nil || len(ips) != 1 || ips[0].Source != "feed:b" {
		t.Fatalf("lost independent membership: %+v %v", ips, err)
	}
}
func TestNestedManualPolicyAgreesAtEdgeAndInspection(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	for _, x := range []struct{ ip, list string }{{"198.51.100.0/24", "allow"}, {"198.51.100.0/25", "block"}, {"198.51.100.16/28", "allow"}, {"198.51.100.17", "block"}} {
		if _, err := sv.AddIP(ctx, x.ip, x.list, 0, "manual", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := sv.Update(ctx, func(c *Config) { c.Enabled = true }); err != nil {
		t.Fatal(err)
	}
	edge, err := sv.EdgeLists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{"198.51.100.1": "allow", "198.51.100.16": "allow", "198.51.100.17": "allow", "198.51.100.128": "allow"} {
		states, err := sv.AddressStatuses(ctx, []string{ip})
		if err != nil || states[ip].Status != want {
			t.Fatalf("%s: %+v %v", ip, states, err)
		}
		addr := netip.MustParseAddr(ip)
		blocked := false
		for _, v := range edge.Manual {
			p, _, _ := NormIP(v)
			blocked = blocked || p.Contains(addr)
		}
		for _, v := range edge.Allow {
			p, _, _ := NormIP(v)
			if p.Contains(addr) {
				blocked = false
			}
		}
		if blocked != (want == "block") {
			t.Fatalf("edge differs for %s: %v", ip, edge.Over)
		}
	}
}
func TestAutoBanDoesNotRenewCoveringNetwork(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	if err := sv.replaceFeed(ctx, "block", "feed:a", "", []string{"192.0.2.0/24"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.AddWAFBan(ctx, "192.0.2.5", 24*time.Hour, ""); !errors.Is(err, ErrAlreadyBlocked) {
		t.Fatal(err)
	}
}
func TestDockerPublishedPortsUseOriginalDestination(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	_, err := sv.st.DB.Exec(`INSERT INTO fw_rules(action,proto,ports,source,enabled,created_at) VALUES('drop','both','8080','192.0.2.0/24',1,0)`)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := sv.Ruleset(ctx, Config{Enabled: true, Policy: "drop"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`oifname "docker0" ct status dnat jump published`, `oifname "br-*" ct status dnat jump published`, `meta l4proto tcp ct original proto-dst { 8080 } drop`, `meta l4proto udp ct original proto-dst { 8080 } drop`, "counter drop\n\t}\n}"} {
		if !strings.Contains(rs, want) {
			t.Errorf("missing %q", want)
		}
	}
}
