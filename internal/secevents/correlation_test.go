package secevents

import (
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/logcenter"
	"github.com/wilsonstar90/lmcwhm/internal/security"
	"testing"
	"time"
)

func TestHealthClassificationNeverExemptsExternalRequests(t *testing.T) {
	base := security.Event{Time: time.Now().Unix(), IP: "127.0.0.1", Host: "127.0.0.1:8080", Method: "GET", URI: "/healthz", Status: 200, Messages: []security.EventRule{{ID: "920350"}}}
	if got := WAFEvent(base, nil); got.Category != "infrastructure" || banEligible(got) {
		t.Fatal(got)
	}
	for _, change := range []func(*security.Event){func(e *security.Event) { e.IP = "192.0.2.1" }, func(e *security.Event) { e.Host = "a.test" }, func(e *security.Event) { e.RequestID = "edge-id" }, func(e *security.Event) { e.Blocked = true }, func(e *security.Event) { e.Status = 403 }, func(e *security.Event) { e.Method = "POST" }, func(e *security.Event) { e.Messages = append(e.Messages, security.EventRule{ID: "942100"}) }} {
		e := base
		change(&e)
		if got := WAFEvent(e, nil); got.Category != "security" {
			t.Fatal("classified user traffic as infrastructure", got)
		}
	}
}
func TestCorrelatedEventsAndCategoryFilters(t *testing.T) {
	sv := testService(t)
	ctx := context.Background()
	now := time.Now().Unix()
	edge, ok := EdgeEvent(logcenter.Access{Time: now, IP: "192.0.2.1", Detect: "rule-test", RequestID: "request-1"}, "a.test")
	if !ok {
		t.Fatal("edge event missing")
	}
	waf := WAFEvent(security.Event{Time: now, IP: "192.0.2.1", RequestID: "request-1", Host: "a.test", Status: 403, Blocked: true}, nil)
	health := WAFEvent(security.Event{Time: now, IP: "127.0.0.1", Host: "127.0.0.1:8080", Method: "GET", URI: "/healthz", Status: 200, Messages: []security.EventRule{{ID: "920350"}}}, nil)
	if err := sv.store(ctx, []Event{edge, waf, health}); err != nil {
		t.Fatal(err)
	}
	page, err := sv.Query(ctx, Filter{From: now - 10, RequestID: "request-1"})
	if err != nil || page.Total != 2 {
		t.Fatal(page, err)
	}
	page, err = sv.Query(ctx, Filter{From: now - 10})
	if err != nil || page.Total != 2 {
		t.Fatal("default health noise filter", page, err)
	}
	page, err = sv.Query(ctx, Filter{From: now - 10, Category: "all"})
	if err != nil || page.Total != 3 {
		t.Fatal("all events lost health records", page, err)
	}
}
