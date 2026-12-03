package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/alert"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/secrets"
)

func TestWAFBlockAlertDelivery(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	box, err := secrets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var sent atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sent.Add(1); w.WriteHeader(http.StatusOK) }))
	defer hook.Close()
	alerts := alert.New(e.srv.Store, box)
	channel, err := alerts.SaveChannel(ctx, alert.Channel{Name: "test", Kind: alert.Webhook, Enabled: true, Config: alert.ChannelConfig{URL: hook.URL}})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := alerts.SaveRule(ctx, alert.Rule{Name: "new local block", Kind: alert.KindFirewallDrop, Enabled: true, Channels: []int64{channel.ID}})
	if err != nil {
		t.Fatal(err)
	}
	fw := firewall.New(e.srv.Store, box, nil)
	s, err := New(Deps{Settings: e.srv.Settings, Store: e.srv.Store, Firewall: fw, Alerts: alerts})
	if err != nil {
		t.Fatal(err)
	}
	if s.Firewall.OnWAFBlock == nil {
		t.Fatal("firewall alert hook was not wired")
	}
	for i := 0; i < 2; i++ {
		if _, err := fw.AddWAFBan(ctx, "198.51.100.31", time.Hour, "test reason"); (i == 0 && err != nil) || (i == 1 && !errors.Is(err, firewall.ErrAlreadyBlocked)) {
			t.Fatal(err)
		}
	}
	events, total, err := alerts.Events(ctx, 20, 0)
	if err != nil || total != 1 || sent.Load() != 1 {
		t.Fatalf("delivery count=%d, events=%d, err=%v", sent.Load(), total, err)
	}
	if events[0].Kind != alert.KindFirewallDrop || events[0].Key != "198.51.100.31" || !strings.Contains(events[0].Body, "test reason") {
		t.Fatalf("wrong event: %+v", events[0])
	}
	rule.Enabled = false
	if _, err := alerts.SaveRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if _, err := fw.AddWAFBan(ctx, "198.51.100.32", time.Hour, ""); err != nil {
		t.Fatal(err)
	}
	if sent.Load() != 1 {
		t.Fatal("disabled rule delivered a message")
	}
}
