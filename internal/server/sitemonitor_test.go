package server

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/sitestats"
)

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
