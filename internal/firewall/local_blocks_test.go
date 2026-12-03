package firewall

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewWAFBlockNotifications(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, ip, existing string
		expired, want      bool
	}{
		{name: "new WAF block", ip: "198.51.100.3", want: true},
		{name: "known exact", ip: "198.51.100.3", existing: "198.51.100.3"},
		{name: "known range", ip: "198.51.100.3", existing: "198.51.100.0/24"},
		{name: "expired range", ip: "198.51.100.3", existing: "198.51.100.0/24", expired: true, want: true},
		{name: "v6 range", ip: "2001:db8:1::3", existing: "2001:db8:1::/48"},
		{name: "v6 novel", ip: "2001:db8:2::3", existing: "2001:db8:1::/48", want: true},
		{name: "whole CIDR covered", ip: "198.51.100.0/25", existing: "198.51.100.0/24"},
		{name: "CIDR only partly covered", ip: "198.51.100.0/24", existing: "198.51.100.0/25", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sv, _ := newSvc(t)
			if tc.existing != "" {
				exp := int64(0)
				if tc.expired {
					exp = time.Now().Add(-time.Hour).Unix()
				}
				if _, err := sv.st.DB.ExecContext(ctx, `INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES(?,'block','feed:test','known',?,1)`, tc.existing, exp); err != nil {
					t.Fatal(err)
				}
			}
			var got []IP
			sv.OnWAFBlock = func(_ context.Context, x IP) { got = append(got, x) }
			if _, err := sv.AddWAFBan(ctx, tc.ip, time.Hour, "WAF reason"); err != nil && !errors.Is(err, ErrAlreadyBlocked) {
				t.Fatal(err)
			}
			if (len(got) == 1) != tc.want {
				t.Fatalf("notifications=%d, want=%v", len(got), tc.want)
			}
			if tc.want && (got[0].Source != "autoban" || got[0].Remark != "WAF reason") {
				t.Fatalf("wrong event: %+v", got[0])
			}
			if _, err := sv.AddWAFBan(ctx, tc.ip, 2*time.Hour, "renew"); !errors.Is(err, ErrAlreadyBlocked) {
				t.Fatal(err)
			}
			if len(got) > 1 {
				t.Fatal("renewal notified twice")
			}
		})
	}
}

func TestWAFBlockDuplicateConcurrency(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	var count atomic.Int32
	sv.OnWAFBlock = func(context.Context, IP) { count.Add(1) }
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := sv.AddWAFBan(ctx, "198.51.100.8", time.Hour, ""); err != nil && !errors.Is(err, ErrAlreadyBlocked) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatalf("duplicate alerts=%d", count.Load())
	}
}

func TestNonWAFBlocksAndRejectedInputsDoNotNotify(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	var got []IP
	sv.OnWAFBlock = func(_ context.Context, x IP) { got = append(got, x) }
	for i, source := range []string{"manual", "mcp", "autoban", "feed:test", "crowdsec"} {
		ip := []string{"198.51.100.1", "198.51.100.2", "198.51.100.3", "198.51.100.4", "198.51.100.5"}[i]
		// A human-readable remark containing 'waf' must not opt in to notifications.
		if _, err := sv.AddIP(ctx, ip, "block", time.Hour, source, "waf 942100"); err != nil {
			t.Fatal(err)
		}
	}
	if err := sv.SyncBans(ctx, "crowdsec", []Ban{{IP: "198.51.100.6", TTL: time.Hour}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.AddIP(ctx, "192.0.2.5", "allow", 0, "manual", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.AddWAFBan(ctx, "192.0.2.5", time.Hour, ""); err != ErrAllowed {
		t.Fatalf("allow policy: %v", err)
	}
	if _, err := sv.AddWAFBan(ctx, "bad", time.Hour, ""); err == nil {
		t.Fatal("invalid IP accepted")
	}
	if len(got) != 0 {
		t.Fatalf("non-WAF or rejected operations notified: %+v", got)
	}
}
