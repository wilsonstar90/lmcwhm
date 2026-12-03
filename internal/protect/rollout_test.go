package protect

import (
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
	"testing"
)

func TestSiteRolloutRollbackIsPreviousBatchOnly(t *testing.T) {
	sv := newSvc(t)
	ctx := context.Background()
	if err := sv.SaveSites(ctx, map[string]webenv.SiteProtect{"a.test": {On: true, Observe: true}, "b.test": {On: true, CC: 20}}); err != nil {
		t.Fatal(err)
	}
	if err := sv.SaveSites(ctx, map[string]webenv.SiteProtect{"a.test": {On: true, Observe: false, CC: 50}}); err != nil {
		t.Fatal(err)
	}
	if err := sv.SaveSites(ctx, map[string]webenv.SiteProtect{"a.test": {CC: -1}}); err == nil {
		t.Fatal("invalid save accepted")
	}
	if err := sv.RollbackSites(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := sv.Sites(ctx)
	if err != nil || !got["a.test"].Observe || got["a.test"].CC != 0 || got["b.test"].CC != 20 {
		t.Fatal(got, err)
	}
}

func TestReviewedPolicyRejectsConcurrentChange(t *testing.T) {
	sv := newSvc(t)
	ctx := context.Background()
	before := map[string]webenv.SiteProtect{"a.test": Default}
	version := SiteVersion(before)
	if err := sv.SaveSites(ctx, map[string]webenv.SiteProtect{"a.test": {On: true, CC: 30}}); err != nil {
		t.Fatal(err)
	}
	if err := sv.SaveSitesExpected(ctx, map[string]webenv.SiteProtect{"a.test": {On: true, Observe: true}}, version); err != ErrChanged {
		t.Fatal("stale preview overwrote concurrent edit", err)
	}
	saved, _ := sv.Sites(ctx)
	if saved["a.test"].CC != 30 {
		t.Fatal(saved)
	}
}

func TestLegacyCDNPolicyCanBeReviewedAndSaved(t *testing.T) {
	sv := newSvc(t)
	ctx := context.Background()
	if _, err := sv.st.DB.Exec(`INSERT INTO site_protect(domain,settings) VALUES('a.test','{"on":true,"cdn_only":true}')`); err != nil {
		t.Fatal(err)
	}
	before, err := sv.Sites(ctx)
	if err != nil || !before["a.test"].CDN {
		t.Fatal(before, err)
	}
	if err := sv.SaveSitesExpected(ctx, before, SiteVersion(before)); err != nil {
		t.Fatal(err)
	}
}
