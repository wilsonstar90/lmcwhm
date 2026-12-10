package sitestats

import (
	"context"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/logcenter"
)

// MonitorPoint is one hour (or a whole day in longer reports).
type MonitorPoint struct {
	T             int64   `json:"t"`
	Requests      int64   `json:"requests"`
	UV            int64   `json:"uv"`
	Bytes         int64   `json:"bytes"`
	S2xx          int64   `json:"s2xx"`
	S3xx          int64   `json:"s3xx"`
	S4xx          int64   `json:"s4xx"`
	S5xx          int64   `json:"s5xx"`
	Spider        int64   `json:"spider"`
	Blocked       int64   `json:"blocked"`
	FakeSpider    int64   `json:"fake_spider"`
	DurationUs    int64   `json:"duration_us"`
	MaxDurationUs int64   `json:"max_duration_us"`
	AvgMs         float64 `json:"avg_ms"`
	MaxMs         float64 `json:"max_ms"`
}

func (p *MonitorPoint) add(x MonitorPoint) {
	p.Requests += x.Requests
	p.Bytes += x.Bytes
	p.S2xx += x.S2xx
	p.S3xx += x.S3xx
	p.S4xx += x.S4xx
	p.S5xx += x.S5xx
	p.Spider += x.Spider
	p.Blocked += x.Blocked
	p.FakeSpider += x.FakeSpider
	p.DurationUs += x.DurationUs
	p.MaxDurationUs = max(p.MaxDurationUs, x.MaxDurationUs)
}

func (p *MonitorPoint) timing() {
	p.AvgMs = 0
	if p.DurationUs > 0 && p.Requests > 0 {
		p.AvgMs = float64(p.DurationUs) / float64(p.Requests) / 1000
	}
	p.MaxMs = float64(p.MaxDurationUs) / 1000
}

type MonitorTop struct {
	Key     string  `json:"key"`
	Hits    int64   `json:"hits"`
	Bytes   int64   `json:"bytes"`
	Errors  int64   `json:"errors"`
	AvgMs   float64 `json:"avg_ms"`
	Country string  `json:"country,omitempty"`
	ASN     uint    `json:"asn,omitempty"`
	Org     string  `json:"org,omitempty"`
}

type MonitorBot struct {
	Name           string `json:"name"`
	IP             string `json:"ip"`
	Hits           int64  `json:"hits"`
	FakeHits       int64  `json:"fake_hits"`
	VerifiedHits   int64  `json:"verified_hits"`
	UnverifiedHits int64  `json:"unverified_hits"`
	Country        string `json:"country,omitempty"`
	ASN            uint   `json:"asn,omitempty"`
	Org            string `json:"org,omitempty"`
}

type MonitorReport struct {
	Domain       string                  `json:"domain"` // empty = every HTTP site
	From         int64                   `json:"from"`
	To           int64                   `json:"to"`
	Daily        bool                    `json:"daily"`
	Total        MonitorPoint            `json:"total"`
	IPs          int64                   `json:"ips"`
	AvgQPS       float64                 `json:"avg_qps"`
	LiveQPS      float64                 `json:"live_qps"`
	Availability float64                 `json:"availability"`
	ErrorRate    float64                 `json:"error_rate"`
	Series       []MonitorPoint          `json:"series"`
	Top          map[string][]MonitorTop `json:"top"`
	Countries    []MonitorTop            `json:"countries"`
	Bots         []MonitorBot            `json:"bots"`
}

// Monitor returns the website monitoring report. An empty domain aggregates all sites.
func (sv *Service) Monitor(ctx context.Context, domain string, days int, country func(string) string, allowed ...[]string) (MonitorReport, error) {
	days = max(1, min(days, keepDays))
	now := sv.now().In(sv.Loc)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, sv.Loc).AddDate(0, 0, -(days - 1))
	return sv.monitor(ctx, domain, from, now, country, allowed...)
}

// MonitorRange returns a report for [from, to), capped at the current time.
func (sv *Service) MonitorRange(ctx context.Context, domain string, from, to time.Time, country func(string) string, allowed ...[]string) (MonitorReport, error) {
	now := sv.now().In(sv.Loc)
	from, to = from.In(sv.Loc), to.In(sv.Loc)
	if to.After(now) {
		to = now
	}
	return sv.monitor(ctx, domain, from, to, country, allowed...)
}

func monitorScope(domain string, allowed ...[]string) (string, []any) {
	scope, args := "domain = ?", []any{domain}
	if domain == "" {
		scope, args = "1=1", nil
	}
	if domain == "" && len(allowed) > 0 && allowed[0] != nil {
		domains := allowed[0]
		if len(domains) == 0 {
			return "1=0", nil
		}
		marks := make([]string, len(domains))
		for i, d := range domains {
			marks[i] = "?"
			args = append(args, d)
		}
		scope = "domain IN (" + strings.Join(marks, ",") + ")"
	}
	return scope, args
}

func (sv *Service) monitor(ctx context.Context, domain string, from, to time.Time, country func(string) string, allowed ...[]string) (MonitorReport, error) {
	rep := MonitorReport{Domain: domain, From: from.Unix(), To: to.Unix(), Daily: to.Sub(from) > 48*time.Hour, Series: []MonitorPoint{}, Top: map[string][]MonitorTop{}, Countries: []MonitorTop{}, Bots: []MonitorBot{}}
	scope, scopeArgs := monitorScope(domain, allowed...)
	withScope := func(extra ...any) []any { return append(append([]any{}, scopeArgs...), extra...) }

	rows, err := sv.st.DB.QueryContext(ctx, `SELECT hour, pv, bytes, s2xx, s3xx, s4xx, s5xx, spider, blocked, duration_us, max_duration_us, fake_spider
		FROM site_stats_hourly WHERE `+scope+` AND hour >= ? AND hour < ? ORDER BY hour`, withScope(from.Unix(), to.Unix())...)
	if err != nil {
		return rep, err
	}
	byT := map[int64]*MonitorPoint{}
	order := []int64{}
	for rows.Next() {
		var p MonitorPoint
		if err := rows.Scan(&p.T, &p.Requests, &p.Bytes, &p.S2xx, &p.S3xx, &p.S4xx, &p.S5xx, &p.Spider, &p.Blocked, &p.DurationUs, &p.MaxDurationUs, &p.FakeSpider); err != nil {
			rows.Close()
			return rep, err
		}
		rep.Total.add(p)
		t := p.T
		if rep.Daily {
			tt := time.Unix(t, 0).In(sv.Loc)
			t = time.Date(tt.Year(), tt.Month(), tt.Day(), 0, 0, 0, 0, sv.Loc).Unix()
		}
		b := byT[t]
		if b == nil {
			b = &MonitorPoint{T: t}
			byT[t] = b
			order = append(order, t)
		}
		b.add(p)
	}
	rows.Close()
	rep.Total.timing()
	if rep.Total.Requests > 0 {
		rep.Availability = 100 * float64(rep.Total.Requests-rep.Total.S5xx) / float64(rep.Total.Requests)
		rep.ErrorRate = 100 * float64(rep.Total.S4xx+rep.Total.S5xx) / float64(rep.Total.Requests)
	}
	rep.AvgQPS = float64(rep.Total.Requests) / float64(max(1, to.Unix()-from.Unix()))

	uvRows, err := sv.st.DB.QueryContext(ctx, `SELECT day, COUNT(*) FROM site_stats_keys WHERE `+scope+` AND day >= ? AND day < ? AND kind = 'ip' AND key != '(other)' GROUP BY day`, withScope(from.Unix(), to.Unix())...)
	if err == nil {
		for uvRows.Next() {
			var day, n int64
			uvRows.Scan(&day, &n)
			if rep.Daily && byT[day] != nil {
				byT[day].UV = n
			}
		}
		uvRows.Close()
	}
	sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT key) FROM site_stats_keys WHERE `+scope+` AND day >= ? AND day < ? AND kind = 'ip' AND key != '(other)'`, withScope(from.Unix(), to.Unix())...).Scan(&rep.IPs)
	rep.Total.UV = rep.IPs
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	for _, t := range order {
		p := *byT[t]
		p.timing()
		rep.Series = append(rep.Series, p)
	}

	for _, kind := range []string{"ip", "url", "ref", "spider", "status"} {
		rows, err := sv.st.DB.QueryContext(ctx, `SELECT key, SUM(hits), SUM(bytes), SUM(errors), SUM(duration_us) FROM site_stats_keys WHERE `+scope+` AND day >= ? AND day < ? AND kind = ?
			GROUP BY key ORDER BY SUM(hits) DESC LIMIT 30`, withScope(from.Unix(), to.Unix(), kind)...)
		if err != nil {
			return rep, err
		}
		list := []MonitorTop{}
		for rows.Next() {
			var x MonitorTop
			var duration int64
			rows.Scan(&x.Key, &x.Hits, &x.Bytes, &x.Errors, &duration)
			if x.Hits > 0 && duration > 0 {
				x.AvgMs = float64(duration) / float64(x.Hits) / 1000
			}
			if kind == "ip" && sv.Geo != nil {
				info := sv.Geo(x.Key)
				x.Country, x.ASN, x.Org = info.Country, info.ASN, info.Org
			}
			list = append(list, x)
		}
		rows.Close()
		rep.Top[kind] = list
	}

	if country == nil && sv.Geo != nil {
		country = func(ip string) string { return sv.Geo(ip).Country }
	}
	if country != nil {
		rows, err := sv.st.DB.QueryContext(ctx, `SELECT key, SUM(hits) FROM site_stats_keys WHERE `+scope+` AND day >= ? AND day < ? AND kind = 'ip' AND key != '(other)'
			GROUP BY key ORDER BY SUM(hits) DESC LIMIT 20000`, withScope(from.Unix(), to.Unix())...)
		if err == nil {
			agg := map[string]int64{}
			for rows.Next() {
				var ip string
				var hits int64
				rows.Scan(&ip, &hits)
				c := country(ip)
				if c == "" {
					c = "??"
				}
				agg[c] += hits
			}
			rows.Close()
			for c, hits := range agg {
				rep.Countries = append(rep.Countries, MonitorTop{Key: c, Hits: hits})
			}
			sort.Slice(rep.Countries, func(i, j int) bool {
				a, b := rep.Countries[i], rep.Countries[j]
				return a.Hits > b.Hits || a.Hits == b.Hits && a.Key < b.Key
			})
			if len(rep.Countries) > 30 {
				rep.Countries = rep.Countries[:30]
			}
		}
	}

	rows, err = sv.st.DB.QueryContext(ctx, `SELECT kind, key, SUM(hits) FROM site_stats_keys WHERE `+scope+` AND day >= ? AND day < ? AND kind IN ('bot_verified', 'bot_fake', 'bot_unverified')
		GROUP BY kind, key ORDER BY SUM(hits) DESC LIMIT 200`, withScope(from.Unix(), to.Unix())...)
	if err == nil {
		bots := map[string]*MonitorBot{}
		for rows.Next() {
			var kind, key string
			var hits int64
			rows.Scan(&kind, &key, &hits)
			name, ip, _ := strings.Cut(key, "|")
			b := bots[key]
			if b == nil {
				b = &MonitorBot{Name: name, IP: ip}
				bots[key] = b
			}
			b.Hits += hits
			switch kind {
			case "bot_fake":
				b.FakeHits += hits
			case "bot_verified":
				b.VerifiedHits += hits
			default:
				b.UnverifiedHits += hits
			}
		}
		rows.Close()
		for _, b := range bots {
			if sv.Geo != nil {
				info := sv.Geo(b.IP)
				b.Country, b.ASN, b.Org = info.Country, info.ASN, info.Org
			}
			rep.Bots = append(rep.Bots, *b)
		}
		sort.Slice(rep.Bots, func(i, j int) bool {
			a, b := rep.Bots[i], rep.Bots[j]
			return a.FakeHits > b.FakeHits || a.FakeHits == b.FakeHits && a.Hits > b.Hits
		})
		if len(rep.Bots) > 50 {
			rep.Bots = rep.Bots[:50]
		}
	}
	return rep, nil
}

// RecentRequests reads the newest requests of one site, or all sites when domain is empty.
func (sv *Service) RecentRequests(ctx context.Context, domain, ip string, limit int, allowed ...[]string) []logcenter.Access {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	domains := []string{domain}
	if domain == "" && len(allowed) > 0 && allowed[0] != nil {
		domains = allowed[0]
	} else if domain == "" && sv.Sites != nil {
		domains = sv.Sites(ctx)
	}
	out := []logcenter.Access{}
	for _, d := range domains {
		tailLines(filepath.Join(sv.LogDir, d+".log"), 2<<20, func(line string) bool {
			a := logcenter.ParseAccess(line)
			if a.Time == 0 || ip != "" && a.IP != ip {
				return true
			}
			a.Site = d
			out = append(out, a)
			return len(out) < limit*4
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

type PathActivity struct {
	Path     string             `json:"path"`
	Sites    []MonitorTop       `json:"sites"`
	Requests []logcenter.Access `json:"requests"`
}

// PathActivity breaks a popular path down by site and reads matching recent raw requests.
func (sv *Service) PathActivity(ctx context.Context, domain, path string, from, to time.Time, limit int, allowed ...[]string) (PathActivity, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	a := PathActivity{Path: path, Sites: []MonitorTop{}, Requests: []logcenter.Access{}}
	scope, args := monitorScope(domain, allowed...)
	args = append(args, path, from.Unix(), to.Unix())
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT domain, SUM(hits), SUM(bytes), SUM(errors), SUM(duration_us) FROM site_stats_keys
		WHERE `+scope+` AND kind = 'url' AND key = ? AND day >= ? AND day < ? GROUP BY domain ORDER BY SUM(hits) DESC`, args...)
	if err != nil {
		return a, err
	}
	for rows.Next() {
		var x MonitorTop
		var duration int64
		if err := rows.Scan(&x.Key, &x.Hits, &x.Bytes, &x.Errors, &duration); err != nil {
			rows.Close()
			return a, err
		}
		if x.Hits > 0 && duration > 0 {
			x.AvgMs = float64(duration) / float64(x.Hits) / 1000
		}
		a.Sites = append(a.Sites, x)
	}
	rows.Close()

	domains := []string{domain}
	if domain == "" && len(allowed) > 0 && allowed[0] != nil {
		domains = allowed[0]
	} else if domain == "" && sv.Sites != nil {
		domains = sv.Sites(ctx)
	}
	for _, d := range domains {
		tailLines(filepath.Join(sv.LogDir, d+".log"), 4<<20, func(line string) bool {
			r := logcenter.ParseAccess(line)
			if r.Time == 0 {
				return true
			}
			if !from.IsZero() && r.Time < from.Unix() {
				return false
			}
			if !to.IsZero() && r.Time >= to.Unix() {
				return true
			}
			p, _, _ := strings.Cut(r.Path, "?")
			if len(p) > 300 {
				p = p[:300]
			}
			if p != path || spider(r.UA) != "" {
				return true
			}
			r.Site = d
			a.Requests = append(a.Requests, r)
			return len(a.Requests) < limit*4
		})
	}
	sort.SliceStable(a.Requests, func(i, j int) bool { return a.Requests[i].Time > a.Requests[j].Time })
	if len(a.Requests) > limit {
		a.Requests = a.Requests[:limit]
	}
	return a, nil
}

// IPActivity combines GeoIP and the request summary / recent behaviour of an address.
type IPActivity struct {
	Info     IPInfo             `json:"info"`
	Summary  MonitorTop         `json:"summary"`
	Requests []logcenter.Access `json:"requests"`
}

func (sv *Service) IPActivity(ctx context.Context, ip string, allowed ...[]string) IPActivity {
	return sv.IPActivityForDomain(ctx, ip, "", allowed...)
}

// IPActivityForDomain keeps both the summary and raw requests within the selected site.
func (sv *Service) IPActivityForDomain(ctx context.Context, ip, domain string, allowed ...[]string) IPActivity {
	a := IPActivity{Info: IPInfo{IP: ip}, Requests: []logcenter.Access{}}
	if sv.Geo != nil {
		a.Info = sv.Geo(ip)
	}
	a.Summary.Key = ip
	var duration int64
	scope, args := monitorScope(domain, allowed...)
	args = append(args, ip)
	sv.st.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(hits),0), COALESCE(SUM(bytes),0), COALESCE(SUM(errors),0), COALESCE(SUM(duration_us),0)
		FROM site_stats_keys WHERE `+scope+` AND kind = 'ip' AND key = ?`, args...).Scan(&a.Summary.Hits, &a.Summary.Bytes, &a.Summary.Errors, &duration)
	if a.Summary.Hits > 0 && duration > 0 {
		a.Summary.AvgMs = float64(duration) / float64(a.Summary.Hits) / 1000
	}
	a.Requests = sv.RecentRequests(ctx, domain, ip, 50, allowed...)
	return a
}

// RequestGroup aggregates matching requests by IP, host, method, path and status.
type RequestGroup struct {
	Method  string `json:"method"`
	IP      string `json:"ip"`
	Host    string `json:"host"`
	Path    string `json:"path"`
	Status  int    `json:"status"`
	Hits    int64  `json:"hits"`
	Blocked int64  `json:"blocked"`
	Last    int64  `json:"last"`
}

// RequestFilter selects the same dimensions used by the monitor's top tables.
type RequestFilter struct {
	Country  string
	Status   int
	Spider   string
	Referrer string
}

func (sv *Service) RequestActivity(ctx context.Context, domain, country string, status int, from, to time.Time, limit int, allowed ...[]string) []RequestGroup {
	return sv.RequestActivityFiltered(ctx, domain, RequestFilter{Country: country, Status: status}, from, to, limit, allowed...)
}

// RequestActivityFiltered reads bounded raw logs without widening allowed sites.
func (sv *Service) RequestActivityFiltered(ctx context.Context, domain string, filter RequestFilter, from, to time.Time, limit int, allowed ...[]string) []RequestGroup {
	country, status := filter.Country, filter.Status
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	domains := []string{domain}
	if domain == "" && len(allowed) > 0 && allowed[0] != nil {
		domains = allowed[0]
	} else if domain == "" && sv.Sites != nil {
		domains = sv.Sites(ctx)
	}
	groups := map[string]*RequestGroup{}
	for _, d := range domains {
		tailLines(filepath.Join(sv.LogDir, d+".log"), 4<<20, func(line string) bool {
			r := logcenter.ParseAccess(line)
			if r.Time == 0 || status != 0 && r.Status != status {
				return true
			}
			if !from.IsZero() && r.Time < from.Unix() {
				return false
			}
			if !to.IsZero() && r.Time >= to.Unix() {
				return true
			}
			if country != "" {
				c := ""
				if sv.Geo != nil {
					c = sv.Geo(r.IP).Country
				}
				if country == "??" && c != "" || country != "??" && c != country {
					return true
				}
			}
			if filter.Spider != "" && spider(r.UA) != filter.Spider {
				return true
			}
			if filter.Referrer != "" {
				ref, err := url.Parse(r.Referer)
				if err != nil || ref.Host == "" || !strings.EqualFold(ref.Hostname(), filter.Referrer) || strings.EqualFold(ref.Hostname(), d) {
					return true
				}
			}
			key := r.IP + "\x00" + r.Host + "\x00" + r.Method + "\x00" + r.Path + "\x00" + strconv.Itoa(r.Status)
			g := groups[key]
			if g == nil {
				g = &RequestGroup{IP: r.IP, Host: r.Host, Method: r.Method, Path: r.Path, Status: r.Status, Last: r.Time}
				groups[key] = g
			}
			g.Hits++
			g.Last = max(g.Last, r.Time)
			if r.Block != "" || r.Status == 403 || r.Status == 429 || r.Status == 444 {
				g.Blocked++
			}
			return true
		})
	}
	out := make([]RequestGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Hits != b.Hits {
			return a.Hits > b.Hits
		}
		if a.Last != b.Last {
			return a.Last > b.Last
		}
		if a.IP != b.IP {
			return a.IP < b.IP
		}
		if a.Host != b.Host {
			return a.Host < b.Host
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Method != b.Method {
			return a.Method < b.Method
		}
		return a.Status < b.Status
	})
	return out[:min(len(out), limit)]
}
