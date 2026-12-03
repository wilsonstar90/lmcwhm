package protect

import (
	"context"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/firewall"
)

func TestSpiderIdentityNeedsLiveProviderFeed(t *testing.T) {
	sv := newSvc(t)
	sv.fw = firewall.New(sv.st, nil, nil)
	ctx := context.Background()
	// Use the public settings method so this fixture follows the real feed key.
	c := sv.fw.FeedConfig(ctx)
	c.Enabled = []string{"googlebot", "bingbot", "all_ai"}
	// Feed configuration saves validate known catalog IDs without fetching data.
	if err := sv.fw.SaveFeeds(ctx, c.Enabled, c.Custom); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		ip, source string
		exp        int64
	}{
		{"192.0.2.1", "feed:googlebot", time.Now().Add(time.Hour).Unix()},
		{"192.0.2.2", "feed:bingbot", time.Now().Add(time.Hour).Unix()},
		{"192.0.2.3", "feed:all_ai", time.Now().Add(time.Hour).Unix()},
	} {
		if _, err := sv.st.DB.Exec(`INSERT INTO fw_ips(ip,list,source,expires_at,created_at) VALUES(?,'trust',?,?,0)`, x.ip, x.source, x.exp); err != nil {
			t.Fatal(err)
		}
	}
	if got := sv.SpiderTrust(ctx, "Google", "192.0.2.1"); got != "verified" {
		t.Fatal(got)
	}
	if got := sv.SpiderTrust(ctx, "Google", "192.0.2.2"); got != "fake" {
		t.Fatalf("other provider trusted: %s", got)
	}
	if got := sv.SpiderTrust(ctx, "OpenAI", "192.0.2.3"); got != "unverified" {
		t.Fatalf("aggregate feed proves identity: %s", got)
	}
	if _, err := sv.st.DB.Exec(`UPDATE fw_ips SET expires_at=1 WHERE source='feed:googlebot'`); err != nil {
		t.Fatal(err)
	}
	if got := sv.SpiderTrust(ctx, "Google", "192.0.2.1"); got != "unverified" {
		t.Fatalf("expired feed falsely accuses: %s", got)
	}
}
