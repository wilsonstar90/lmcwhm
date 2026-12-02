package firewall

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestQueryIPsAllSourcesAndPagination(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	tx, err := sv.st.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 537; i++ {
		list, source := "block", "feed:test"
		if i%3 == 0 {
			list, source = "allow", "manual"
		}
		if i%3 == 1 {
			list, source = "trust", "feed:googlebot"
		}
		if _, err = tx.Exec(`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES(?,?,?,?,0,1)`, fmt.Sprintf("198.18.%d.%d", i/256, i%256), list, source, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for offset := 0; ; {
		p, err := sv.QueryIPs(ctx, IPFilter{Limit: 100, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		if p.Total != 537 {
			t.Fatalf("total=%d", p.Total)
		}
		for _, x := range p.Items {
			if seen[x.ID] {
				t.Fatal("duplicate page entry")
			}
			seen[x.ID] = true
		}
		offset += len(p.Items)
		if !p.HasMore {
			break
		}
	}
	if len(seen) != 537 {
		t.Fatalf("lost entries: %d", len(seen))
	}
	p, err := sv.QueryIPs(ctx, IPFilter{List: "trust", Source: "feed:googlebot", Query: "198.18.0.", Limit: 500})
	if err != nil || p.Total != 85 {
		t.Fatalf("filtered total %d: %v", p.Total, err)
	}
	if _, err := sv.st.DB.Exec(`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES('203.0.113.4','block','autoban','expired',?,1)`, time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	p, _ = sv.QueryIPs(ctx, IPFilter{Source: "autoban"})
	if p.Total != 0 {
		t.Fatal("expired entry included by default")
	}
	p, _ = sv.QueryIPs(ctx, IPFilter{Source: "autoban", IncludeExpired: true})
	if p.Total != 1 {
		t.Fatal("expired entry unavailable")
	}
}
