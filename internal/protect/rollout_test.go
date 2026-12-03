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

func TestMultipleSnapshotsRestoreOnlyReviewedSites(t *testing.T) {
	sv := newSvc(t)
	ctx := context.Background()
	for _, by := range []map[string]webenv.SiteProtect{{"a.test": {On: true, CC: 10}}, {"a.test": {On: true, CC: 20}}, {"b.test": {On: true, CC: 50}}} {
		if err := sv.SaveSites(ctx, by); err != nil {
			t.Fatal(err)
		}
	}
	history, err := sv.History(ctx, 50, 0)
	if err != nil || len(history) != 3 {
		t.Fatal(history, err)
	}
	previous, err := sv.RestoreItems(ctx, history[1].ID)
	if err != nil || previous["a.test"].CC != 10 || len(previous) != 1 {
		t.Fatal(previous, err)
	}
	current, _ := sv.Sites(ctx)
	version := SiteVersion(map[string]webenv.SiteProtect{"a.test": current["a.test"]})
	if err := sv.SaveSitesExpected(ctx, previous, version); err != nil {
		t.Fatal(err)
	}
	got, _ := sv.Sites(ctx)
	if got["a.test"].CC != 10 || got["b.test"].CC != 50 {
		t.Fatal(got)
	}
	if err := sv.SaveSitesExpected(ctx, previous, version); err != ErrChanged {
		t.Fatal("stale restore accepted", err)
	}
	history, _ = sv.History(ctx, 50, 0)
	if len(history) != 4 {
		t.Fatal("restore not historized", history)
	}
}
