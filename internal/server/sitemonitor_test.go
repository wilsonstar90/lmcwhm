package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/auth"
	"github.com/wilsonstar90/lmcwhm/internal/secevents"
	"github.com/wilsonstar90/lmcwhm/internal/site"
	"github.com/wilsonstar90/lmcwhm/internal/sitestats"
)

func TestSiteMonitorIPSelectedDomain(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	dir := t.TempDir()
	e.srv.Stats = sitestats.New(e.srv.Store, dir, time.UTC)
	e.srv.Stats.Sites = func(context.Context) []string { return []string{"a.test", "b.test"} }
	e.srv.Sites = site.NewService(e.srv.Store, nil, nil, nil, nil)
	e.srv.Events = secevents.New(e.srv.Store, dir, "")
	for i, domain := range []string{"a.test", "b.test"} {
		_, err := e.srv.Store.DB.Exec(`INSERT INTO sites(id, domain, type, root, created_at, updated_at) VALUES(?,?,'static','/synthetic',0,0)`, i+1, domain)
		if err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf("203.0.113.1 - - [%s] \"GET /%s HTTP/2\" 200 100 \"-\" \"Mozilla\" \"www.%s\"\n", time.Now().Format("02/Jan/2006:15:04:05 -0700"), domain, domain)
		if err := os.WriteFile(filepath.Join(dir, domain+".log"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := e.srv.Stats.Ingest(ctx, domain); err != nil {
			t.Fatal(err)
		}
		_, err = e.srv.Store.DB.Exec(`INSERT INTO sec_events(time,ip,site,action,source) VALUES(?,'203.0.113.1',?,'blocked','waf')`, time.Now().Unix(), domain)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, domain string
		user         auth.User
		status, hits int
	}{
		{"selected", "a.test", auth.User{IsAdmin: true}, 200, 1},
		{"all", "", auth.User{IsAdmin: true}, 200, 2},
		{"restricted", "", auth.User{Sites: []int64{1}}, 200, 1},
		{"forbidden", "b.test", auth.User{Sites: []int64{1}}, 403, 0},
		{"unknown", "unknown.test", auth.User{IsAdmin: true}, 403, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/sitemonitor/ip?ip=203.0.113.1&domain="+tc.domain, nil)
			r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{User: tc.user}))
			w := httptest.NewRecorder()
			e.srv.handleSiteMonitorIP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if tc.status != 200 {
				return
			}
			var out struct {
				Activity sitestats.IPActivity `json:"activity"`
				Events   []secevents.Event    `json:"events"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if int(out.Activity.Summary.Hits) != tc.hits || len(out.Activity.Requests) != tc.hits || len(out.Events) != tc.hits {
				t.Fatalf("scope mismatch: %+v", out)
			}
			for _, event := range out.Events {
				if tc.domain != "" && event.Site != tc.domain {
					t.Fatalf("event outside site: %+v", event)
				}
			}
		})
	}
}

func TestSiteMonitorRange(t *testing.T) {
	loc := time.FixedZone("HKT", 8*60*60)
	s := &Server{Stats: sitestats.New(nil, "", loc)}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	from := today.AddDate(0, 0, -2)
	r := httptest.NewRequest("GET", "/sitemonitor?from="+from.Format("2006-01-02")+"&to="+today.Format("2006-01-02"), nil)
	gotFrom, gotTo, err := s.siteMonitorRange(r)
	if err != nil || !gotFrom.Equal(from) || !gotTo.Equal(today.AddDate(0, 0, 1)) {
		t.Fatalf("range: from=%v to=%v err=%v", gotFrom, gotTo, err)
	}
	r = httptest.NewRequest("GET", "/sitemonitor?date="+from.Format("2006-01-02"), nil)
	gotFrom, gotTo, err = s.siteMonitorRange(r)
	if err != nil || !gotFrom.Equal(from) || !gotTo.Equal(from.AddDate(0, 0, 1)) {
		t.Fatalf("single day: from=%v to=%v err=%v", gotFrom, gotTo, err)
	}
	invalid := []string{
		"?from=bad&to=bad",
		"?from=" + today.Format("2006-01-02") + "&to=" + from.Format("2006-01-02"),
		"?from=" + today.AddDate(0, 0, -30).Format("2006-01-02") + "&to=" + today.Format("2006-01-02"),
		"?from=" + today.Format("2006-01-02") + "&to=" + today.AddDate(0, 0, 1).Format("2006-01-02"),
	}
	for _, query := range invalid {
		r = httptest.NewRequest("GET", "/sitemonitor"+query, nil)
		if _, _, err := s.siteMonitorRange(r); err == nil || err.Error() != "monitor.invalid_date_range" {
			t.Fatalf("expected invalid range for %q, got %v", query, err)
		}
	}
}

func TestRequestActivityDayCountAndOffset(t *testing.T) {
	loc := time.FixedZone("HKT", 8*60*60)
	s := &Server{Deps: Deps{Stats: sitestats.New(nil, "", loc)}}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	cases := []struct {
		query    string
		from, to time.Time
	}{
		{"?days=1", today, now},
		{"?days=7", today.AddDate(0, 0, -6), now},
		{"?days=30", today.AddDate(0, 0, -29), now},
		{"?day=0", today, today.AddDate(0, 0, 1)},
		{"?day=1", today.AddDate(0, 0, -1), today},
		{"?from=" + today.AddDate(0, 0, -2).Format("2006-01-02") + "&to=" + today.Format("2006-01-02"), today.AddDate(0, 0, -2), today.AddDate(0, 0, 1)},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/sitemonitor/activity"+tc.query, nil)
		from, to, err := s.requestActivityRange(r, now)
		if err != nil || !from.Equal(tc.from) || !to.Equal(tc.to) {
			t.Fatalf("%s: got %v..%v err=%v; want %v..%v", tc.query, from, to, err, tc.from, tc.to)
		}
	}
}
