package server

import (
	"context"
	"testing"

	"github.com/wilsonstar90/lmcwhm/internal/alert"
	"github.com/wilsonstar90/lmcwhm/internal/secrets"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.3.1", "v0.3.0", true}, {"v0.3.0", "v0.3.0", false}, {"v0.2.9", "v0.3.0", false},
		{"v0.10.0", "v0.9.9", true}, {"v0.3.0", "v0.3.0-dev", true}, {"v0.3.1", "v0.3.1-2-g96820c8-dirty", false}, {"v1.0.0", "0.9.0", true},
	} {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%s, %s) = %v", c.latest, c.current, got)
		}
	}
}

func TestMaintenanceFailureAppearsOnceInMessageBox(t *testing.T) {
	e := newEnv(t, nil)
	box, err := secrets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Alerts = alert.New(e.srv.Store, box)
	e.srv.recordMaintenanceFailure("== lmcwhm update by admin at 2026-11-28\nweb.port_busy: 6081\n== exit 1", 1)
	e.srv.recordMaintenanceFailure("== lmcwhm update by admin at 2026-11-28\nweb.port_busy: 6081\n== exit 1", 1)
	_, total, err := e.srv.Alerts.Events(context.Background(), 10, 0)
	if err != nil || total != 1 {
		t.Fatalf("maintenance alert count = %d, %v", total, err)
	}
	e.srv.recordMaintenanceFailure("== lmcwhm update by admin at 2026-11-29\n== exit 1", 1)
	_, total, _ = e.srv.Alerts.Events(context.Background(), 10, 0)
	if total != 2 {
		t.Fatalf("a new failure was not recorded: %d", total)
	}
}
