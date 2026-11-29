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
