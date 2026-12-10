package sitestats

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/store"
)

func timedLine(t time.Time, ip, path string, status int, ua string, seconds float64) string {
	return fmt.Sprintf("%s - - [%s] \"GET %s HTTP/2\" %d 100 \"-\" %q \"a.com\" \"-\" \"-\" \"%.3f\" \"%.3f\"\n",
		ip, t.Format("02/Jan/2006:15:04:05 -0700"), path, status, ua, seconds, seconds)
}

func TestIPActivitySiteScope(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sv := New(st, dir, time.UTC)
	sv.Sites = func(context.Context) []string { return []string{"a.com", "b.com"} }
	ctx := context.Background()
	now := time.Now().UTC()
	for i, domain := range []string{"a.com", "b.com"} {
		body := strings.Repeat(timedLine(now, "203.0.113.1", "/"+domain, 200+i*300, "Mozilla", .1+float64(i)*.1), 60)
		if err := os.WriteFile(filepath.Join(dir, domain+".log"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := sv.Ingest(ctx, domain); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, domain string
		allowed      []string
		hits, errors int64
		avg          float64
	}{
		{"selected", "a.com", nil, 60, 0, 100},
		{"other", "b.com", nil, 60, 60, 200},
		{"all", "", nil, 120, 60, 150},
		{"restricted", "", []string{"a.com"}, 60, 0, 100},
		{"empty", "", []string{}, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := sv.IPActivityForDomain(ctx, "203.0.113.1", tc.domain, tc.allowed)
			if a.Summary.Hits != tc.hits || a.Summary.Errors != tc.errors || math.Abs(a.Summary.AvgMs-tc.avg) > .001 {
				t.Fatalf("summary outside scope: %+v", a.Summary)
			}
			if int64(len(a.Requests)) != min(tc.hits, 50) {
				t.Fatalf("requests: %d", len(a.Requests))
			}
			for _, r := range a.Requests {
				if tc.domain != "" && r.Site != tc.domain || tc.name == "restricted" && r.Site != "a.com" {
					t.Fatalf("request outside scope: %+v", r)
				}
			}
		})
	}
}

func TestMonitorReportAndIPActivity(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	loc := time.UTC
	now := time.Date(2026, 11, 29, 12, 30, 0, 0, loc)
	sv := New(st, dir, loc)
	sv.now = func() time.Time { return now }
	sv.Sites = func(context.Context) []string { return []string{"a.com"} }
	sv.Geo = func(ip string) IPInfo { return IPInfo{IP: ip, Country: "HK", ASN: 123, Org: "Example"} }
	sv.SpiderTrust = func(_ context.Context, _, ip string) string {
		if ip == "66.249.66.1" {
			return "verified"
		}
		return "fake"
	}
	body := timedLine(now.Add(-time.Minute), "203.0.113.1", "/", 200, "Mozilla", 0.100) +
		timedLine(now.Add(-time.Minute), "203.0.113.1", "/error", 500, "Mozilla", 0.200) +
		timedLine(now.Add(-time.Minute), "66.249.66.1", "/", 200, "Googlebot", 0.050) +
		timedLine(now.Add(-time.Minute), "192.0.2.1", "/fake", 200, "Googlebot", 0.050)
	if err := os.WriteFile(filepath.Join(dir, "a.com.log"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := sv.Ingest(ctx, "a.com"); err != nil {
		t.Fatal(err)
	}
	rep, err := sv.Monitor(ctx, "", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Total.Requests != 4 || rep.Total.UV != 1 || rep.IPs != 1 || rep.Total.S5xx != 1 || rep.Total.FakeSpider != 1 {
		t.Fatalf("monitor totals: %+v", rep.Total)
	}
	if math.Abs(rep.Availability-75) > 0.01 || math.Abs(rep.ErrorRate-25) > 0.01 || math.Abs(rep.Total.AvgMs-100) > 0.01 || rep.Total.MaxMs != 200 {
		t.Fatalf("monitor rates: %+v availability=%f error=%f", rep.Total, rep.Availability, rep.ErrorRate)
	}
	if len(rep.Bots) != 2 {
		t.Fatalf("bots: %+v", rep.Bots)
	}
	byIP := map[string]MonitorBot{}
	for _, b := range rep.Bots {
		byIP[b.IP] = b
	}
	if byIP["66.249.66.1"].VerifiedHits != 1 || byIP["192.0.2.1"].FakeHits != 1 {
		t.Fatalf("bot verification: %+v", rep.Bots)
	}
	if len(rep.Top["url"]) == 0 || rep.Top["url"][0].AvgMs == 0 || rep.Countries[0].Key != "HK" {
		t.Fatalf("monitor tops: %+v", rep.Top)
	}
	activity := sv.IPActivity(ctx, "203.0.113.1")
	if activity.Summary.Hits != 2 || activity.Summary.Errors != 1 || math.Abs(activity.Summary.AvgMs-150) > 0.01 || len(activity.Requests) != 2 {
		t.Fatalf("IP activity: %+v", activity)
	}
	other := timedLine(now, "198.51.100.1", "/other", 200, "Mozilla", 0.01)
	if err := os.WriteFile(filepath.Join(dir, "b.com.log"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sv.Ingest(ctx, "b.com"); err != nil {
		t.Fatal(err)
	}
	all, err := sv.Monitor(ctx, "", 1, nil)
	if err != nil || all.Total.Requests != 5 {
		t.Fatalf("all-site report: %+v %v", all.Total, err)
	}
	restricted, err := sv.Monitor(ctx, "", 1, nil, []string{"a.com"})
	if err != nil || restricted.Total.Requests != 4 {
		t.Fatalf("site-restricted report: %+v %v", restricted.Total, err)
	}
	none, err := sv.Monitor(ctx, "", 1, nil, []string{})
	if err != nil || none.Total.Requests != 0 {
		t.Fatalf("empty site scope: %+v %v", none.Total, err)
	}
	unrestricted, err := sv.Monitor(ctx, "", 1, nil, []string(nil))
	if err != nil || unrestricted.Total.Requests != 5 {
		t.Fatalf("nil unrestricted scope: %+v %v", unrestricted.Total, err)
	}
}

func TestMonitorRange(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	loc := time.FixedZone("HKT", 8*60*60)
	now := time.Date(2026, 11, 29, 12, 30, 0, 0, loc)
	sv := New(st, dir, loc)
	sv.now = func() time.Time { return now }
	sv.Sites = func(context.Context) []string { return []string{"a.com", "b.com"} }
	body := timedLine(time.Date(2026, 11, 27, 10, 0, 0, 0, loc), "203.0.113.1", "/one", 200, "Mozilla", 0.1) +
		timedLine(time.Date(2026, 11, 27, 11, 0, 0, 0, loc), "203.0.113.2", "/two", 200, "Mozilla", 0.1) +
		timedLine(time.Date(2026, 11, 28, 10, 0, 0, 0, loc), "203.0.113.3", "/three", 200, "Mozilla", 0.1) +
		timedLine(time.Date(2026, 11, 29, 10, 0, 0, 0, loc), "203.0.113.4", "/four", 200, "Mozilla", 0.1)
	if err := os.WriteFile(filepath.Join(dir, "a.com.log"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := sv.Ingest(ctx, "a.com"); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 27, 0, 0, 0, 0, loc)
	one, err := sv.MonitorRange(ctx, "", day, day.AddDate(0, 0, 1), nil, []string(nil))
	if err != nil || one.Total.Requests != 2 || one.Total.UV != 2 || len(one.Series) != 2 {
		t.Fatalf("single-day range: total=%+v series=%+v err=%v", one.Total, one.Series, err)
	}
	if one.From != day.Unix() || one.To != day.AddDate(0, 0, 1).Unix() {
		t.Fatalf("single-day boundaries: from=%d to=%d", one.From, one.To)
	}
	next, err := sv.MonitorRange(ctx, "", day.AddDate(0, 0, 1), day.AddDate(0, 0, 2), nil)
	if err != nil || next.Total.Requests != 1 || next.Total.UV != 1 {
		t.Fatalf("next-day range: %+v %v", next.Total, err)
	}
	all, err := sv.MonitorRange(ctx, "", day, day.AddDate(0, 0, 3), nil)
	if err != nil || all.Total.Requests != 4 || !all.Daily || len(all.Series) != 3 {
		t.Fatalf("multi-day range: total=%+v daily=%v series=%+v err=%v", all.Total, all.Daily, all.Series, err)
	}
	other := timedLine(day.Add(12*time.Hour), "198.51.100.1", "/one?source=b", 200, "Mozilla", 0.2)
	if err := os.WriteFile(filepath.Join(dir, "b.com.log"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sv.Ingest(ctx, "b.com"); err != nil {
		t.Fatal(err)
	}
	activity, err := sv.PathActivity(ctx, "", "/one", day, day.AddDate(0, 0, 1), 100)
	if err != nil || len(activity.Sites) != 2 || len(activity.Requests) != 2 {
		t.Fatalf("path activity: %+v %v", activity, err)
	}
	for _, request := range activity.Requests {
		if request.Site == "" || request.IP == "" || request.Path == "" {
			t.Fatalf("path request source: %+v", request)
		}
	}
	restricted, err := sv.PathActivity(ctx, "", "/one", day, day.AddDate(0, 0, 1), 100, []string{"a.com"})
	if err != nil || len(restricted.Sites) != 1 || restricted.Sites[0].Key != "a.com" || len(restricted.Requests) != 1 {
		t.Fatalf("restricted path activity: %+v %v", restricted, err)
	}
	none, err := sv.PathActivity(ctx, "", "/one", day, day.AddDate(0, 0, 1), 100, []string{})
	if err != nil || len(none.Sites) != 0 || len(none.Requests) != 0 {
		t.Fatalf("empty path scope: %+v %v", none, err)
	}
}

func TestRequestActivity(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	loc := time.UTC
	now := time.Date(2026, 11, 29, 12, 30, 0, 0, loc)
	sv := New(st, dir, loc)
	sv.Sites = func(context.Context) []string { return []string{"a.com"} }
	sv.Geo = func(ip string) IPInfo {
		if ip == "203.0.113.2" {
			return IPInfo{IP: ip, Country: "JP"}
		}
		return IPInfo{IP: ip, Country: "HK"}
	}
	body := timedLine(now.Add(-time.Minute), "203.0.113.1", "/blocked", 403, "Mozilla", 0.1) +
		timedLine(now.Add(-time.Minute), "203.0.113.1", "/blocked", 403, "Mozilla", 0.1) +
		timedLine(now.Add(-time.Minute), "203.0.113.1", "/ok", 200, "Mozilla", 0.1) +
		timedLine(now.Add(-time.Minute), "203.0.113.2", "/other", 403, "Mozilla", 0.1)
	if err := os.WriteFile(filepath.Join(dir, "a.com.log"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	groups := sv.RequestActivity(ctx, "", "", 403, time.Time{}, time.Time{}, 100)
	if len(groups) != 2 || groups[0].IP != "203.0.113.1" || groups[0].Hits != 2 || groups[0].Blocked != 2 {
		t.Fatalf("status groups: %+v", groups)
	}
	country := sv.RequestActivity(ctx, "", "JP", 403, time.Time{}, time.Time{}, 100)
	if len(country) != 1 || country[0].IP != "203.0.113.2" || country[0].Path != "/other" {
		t.Fatalf("country groups: %+v", country)
	}
	none := sv.RequestActivity(ctx, "", "", 403, now.Add(time.Hour), time.Time{}, 100)
	if len(none) != 0 {
		t.Fatalf("future range: %+v", none)
	}
}

func BenchmarkIngest(b *testing.B) {
	dir := b.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	sv := New(st, dir, time.UTC)
	now := time.Date(2026, 11, 29, 12, 30, 0, 0, time.UTC)
	sv.now = func() time.Time { return now }
	var body strings.Builder
	for i := range 1000 {
		body.WriteString(timedLine(now, fmt.Sprintf("203.0.113.%d", i%20), fmt.Sprintf("/page/%d", i%50), 200, "Mozilla", 0.1))
	}
	for b.Loop() {
		if err := os.WriteFile(filepath.Join(dir, "a.com.log"), []byte(body.String()), 0o644); err != nil {
			b.Fatal(err)
		}
		st.DB.Exec(`DELETE FROM site_stats_cursor WHERE domain = 'a.com'`)
		if err := sv.Ingest(context.Background(), "a.com"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCrawlerAndReferrerActivity(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	sv := New(st, dir, time.UTC)
	sv.Sites = func(context.Context) []string { return []string{"a.com", "private.com"} }
	one := timedLine(now, "203.0.113.1", "/one", 200, "facebookexternalhit/1.1", 0.1)
	two := timedLine(now, "203.0.113.1", "/one", 403, "facebookexternalhit/1.1", 0.2)
	three := timedLine(now, "203.0.113.2", "/two", 101, "Googlebot/1.0", 0.3)
	one = strings.Replace(one, `"-" "facebook`, `"https://Source.Example/path" "facebook`, 1)
	two = strings.Replace(two, `"-" "facebook`, `"https://source.example/other" "facebook`, 1)
	body := one + two + three
	if err := os.WriteFile(filepath.Join(dir, "a.com.log"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.com.log"), []byte(one), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	from, to := now.Add(-time.Hour), now.Add(time.Hour)
	bot := sv.RequestActivityFiltered(ctx, "", RequestFilter{Spider: "Facebook"}, from, to, 100, []string{"a.com"})
	if len(bot) != 2 {
		t.Fatalf("bot groups preserve separate status codes and site permissions: %#v", bot)
	}
	for _, g := range bot {
		if g.IP != "203.0.113.1" || g.Method != "GET" || g.Hits != 1 || (g.Status != 200 && g.Status != 403) {
			t.Fatalf("bot group: %#v", g)
		}
	}
	ref := sv.RequestActivityFiltered(ctx, "", RequestFilter{Referrer: "source.example"}, from, to, 100, []string{"a.com"})
	if len(ref) != 2 {
		t.Fatalf("referrer hostname matching: %#v", ref)
	}
	switching := sv.RequestActivity(ctx, "a.com", "", 101, from, to, 100)
	if len(switching) != 1 || switching[0].Path != "/two" {
		t.Fatalf("status 101: %#v", switching)
	}
	denied := sv.RequestActivityFiltered(ctx, "", RequestFilter{Spider: "Facebook"}, from, to, 100, []string{})
	if len(denied) != 0 {
		t.Fatalf("empty site scope must deny results: %#v", denied)
	}
}
