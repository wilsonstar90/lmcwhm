package server

import (
	"errors"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wilsonstar90/lmcwhm/internal/secevents"
	"github.com/wilsonstar90/lmcwhm/internal/site"
	"github.com/wilsonstar90/lmcwhm/internal/sitestats"
)

type monitorSite struct {
	ID           int64  `json:"id"`
	Domain       string `json:"domain"`
	Type         string `json:"type"`
	Stopped      bool   `json:"stopped"`
	Passthrough  bool   `json:"passthrough"`
	LogAvailable bool   `json:"log_available"`
}

func (s *Server) siteMonitorRoutes(r chi.Router) {
	if s.Stats == nil || s.Sites == nil {
		return
	}
	r.Get("/sitemonitor", s.handleSiteMonitor)
	r.Get("/sitemonitor/sites", s.handleSiteMonitorSites)
	r.Get("/sitemonitor/live", s.handleSiteMonitorLive)
	r.Get("/sitemonitor/logs", s.handleSiteMonitorLogs)
	r.Get("/sitemonitor/path", s.handleSiteMonitorPath)
	r.Get("/security/ip-status", s.handleIPStatuses)
	r.Get("/sitemonitor/ip-status", s.handleIPStatuses)
	r.Get("/sitemonitor/ip", s.handleSiteMonitorIP)
	r.Get("/security/ip", s.handleSiteMonitorIP)
	r.Get("/sitemonitor/activity", s.handleRequestActivity)
	r.Get("/security/activity", s.handleRequestActivity)
}

func (s *Server) monitorSites(r *http.Request) ([]site.Site, error) {
	list, err := s.Sites.List(r.Context())
	if err != nil {
		return nil, err
	}
	u := sessionFrom(r).User
	out := list[:0]
	for _, st := range list {
		if u.CanSite(st.ID) {
			out = append(out, st)
		}
	}
	return out, nil
}

func (s *Server) monitorAllowedDomains(r *http.Request) []string {
	if len(sessionFrom(r).User.Sites) == 0 {
		return nil
	}
	list, err := s.monitorSites(r)
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, st := range list {
		if !st.Passthrough {
			out = append(out, st.Domain)
		}
	}
	return out
}

func (s *Server) monitorDomain(r *http.Request) (string, error) {
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if domain == "" {
		return "", nil
	}
	list, err := s.monitorSites(r)
	if err != nil {
		return "", err
	}
	for _, st := range list {
		if st.Domain == domain && !st.Passthrough {
			return domain, nil
		}
	}
	return "", errForbidden
}

func (s *Server) handleSiteMonitorSites(w http.ResponseWriter, r *http.Request) {
	list, err := s.monitorSites(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	items := []monitorSite{}
	for _, st := range list {
		_, logErr := os.Stat(filepath.Join(s.Stats.LogDir, st.Domain+".log"))
		items = append(items, monitorSite{ID: st.ID, Domain: st.Domain, Type: st.Type, Stopped: st.Stopped, Passthrough: st.Passthrough, LogAvailable: logErr == nil})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) siteMonitorRange(r *http.Request) (time.Time, time.Time, error) {
	loc := s.Stats.Loc
	if loc == nil {
		loc = time.Local
	}
	q := r.URL.Query()
	fromText, toText := q.Get("from"), q.Get("to")
	if date := q.Get("date"); fromText == "" && toText == "" && date != "" {
		fromText, toText = date, date
	}
	if fromText == "" && toText == "" {
		return time.Time{}, time.Time{}, nil
	}
	from, fromErr := time.ParseInLocation("2006-01-02", fromText, loc)
	to, toErr := time.ParseInLocation("2006-01-02", toText, loc)
	if fromErr != nil || toErr != nil || to.Before(from) || from.AddDate(0, 0, 30).Before(to.AddDate(0, 0, 1)) {
		return time.Time{}, time.Time{}, errors.New("monitor.invalid_date_range")
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if from.Before(today.AddDate(0, 0, -29)) || to.After(today) {
		return time.Time{}, time.Time{}, errors.New("monitor.invalid_date_range")
	}
	return from, to.AddDate(0, 0, 1), nil
}

func (s *Server) handleSiteMonitor(w http.ResponseWriter, r *http.Request) {
	domain, err := s.monitorDomain(r)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	from, to, err := s.siteMonitorRange(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.freshStats(r.Context())
	var rep sitestats.MonitorReport
	if from.IsZero() {
		rep, err = s.Stats.Monitor(r.Context(), domain, intParam(r, "days", 1, 30), nil, s.monitorAllowedDomains(r))
	} else {
		rep, err = s.Stats.MonitorRange(r.Context(), domain, from, to, nil, s.monitorAllowedDomains(r))
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleSiteMonitorLive(w http.ResponseWriter, r *http.Request) {
	domain, err := s.monitorDomain(r)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	domains := []string{}
	if domain != "" {
		domains = []string{domain}
	} else if list, err := s.monitorSites(r); err == nil {
		for _, st := range list {
			if !st.Passthrough {
				domains = append(domains, st.Domain)
			}
		}
	}
	writeJSON(w, http.StatusOK, s.Stats.Live(r.Context(), domains))
}

func (s *Server) handleSiteMonitorLogs(w http.ResponseWriter, r *http.Request) {
	domain, err := s.monitorDomain(r)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	ip := strings.TrimSpace(r.URL.Query().Get("ip"))
	if ip != "" {
		if _, err := netip.ParseAddr(ip); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("monitor.invalid_ip"))
			return
		}
	}
	s.freshStats(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"items": s.Stats.RecentRequests(r.Context(), domain, ip, 100, s.monitorAllowedDomains(r))})
}

func (s *Server) handleSiteMonitorPath(w http.ResponseWriter, r *http.Request) {
	domain, err := s.monitorDomain(r)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" || len(path) > 300 || strings.ContainsAny(path, "\x00\r\n") {
		writeErr(w, http.StatusBadRequest, errors.New("monitor.invalid_path"))
		return
	}
	from, to, err := s.siteMonitorRange(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if from.IsZero() {
		loc := s.Stats.Loc
		if loc == nil {
			loc = time.Local
		}
		now := time.Now().In(loc)
		to = now
		from = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -(intParam(r, "days", 1, 30) - 1))
	}
	s.freshStats(r.Context())
	activity, err := s.Stats.PathActivity(r.Context(), domain, path, from, to, 100, s.monitorAllowedDomains(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	types := map[string]string{}
	if list, listErr := s.monitorSites(r); listErr == nil {
		for _, st := range list {
			types[st.Domain] = st.Type
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": activity.Path, "sites": activity.Sites, "requests": activity.Requests, "site_types": types})
}

func (s *Server) handleSiteMonitorIP(w http.ResponseWriter, r *http.Request) {
	ip := strings.TrimSpace(r.URL.Query().Get("ip"))
	if _, err := netip.ParseAddr(ip); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("monitor.invalid_ip"))
		return
	}
	s.freshStats(r.Context())
	activity := s.Stats.IPActivity(r.Context(), ip, s.monitorAllowedDomains(r))
	events := []secevents.Event{}
	if s.Events != nil {
		s.Events.Collect(r.Context(), nil)
		page, err := s.Events.Query(r.Context(), secevents.Filter{From: time.Now().AddDate(0, 0, -30).Unix(), IP: ip, Limit: 50})
		if err == nil {
			events = page.Items
		}
	}
	if list, err := s.monitorSites(r); err == nil {
		u := sessionFrom(r).User
		if len(u.Sites) > 0 {
			hosts := map[string]bool{}
			domains := map[string]bool{}
			for _, st := range list {
				domains[st.Domain] = true
				for _, h := range st.Hosts() {
					hosts[strings.ToLower(h)] = true
				}
			}
			requests := activity.Requests[:0]
			for _, item := range activity.Requests {
				if hosts[strings.ToLower(strings.Split(item.Host, ":")[0])] {
					requests = append(requests, item)
				}
			}
			activity.Requests = requests
			filtered := events[:0]
			for _, event := range events {
				if domains[event.Site] {
					filtered = append(filtered, event)
				}
			}
			events = filtered
			activity.Summary = sitestats.MonitorTop{Key: ip}
			for _, item := range requests {
				activity.Summary.Hits++
				activity.Summary.Bytes += item.Bytes
				if item.Status >= 400 {
					activity.Summary.Errors++
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": activity, "events": events})
}

func (s *Server) handleRequestActivity(w http.ResponseWriter, r *http.Request) {
	domain, err := s.monitorDomain(r)
	if err != nil {
		writeErr(w, http.StatusForbidden, err)
		return
	}
	country := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("country")))
	spider := strings.TrimSpace(r.URL.Query().Get("spider"))
	referrer := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("ref")))
	status := 0
	if text := strings.TrimSpace(r.URL.Query().Get("status")); text != "" {
		status = intParam(r, "status", 0, 999)
	}
	if country == "" && status == 0 && spider == "" && referrer == "" || len(spider) > 80 || len(referrer) > 253 || strings.ContainsAny(spider+referrer, "\x00\r\n") || status != 0 && (status < 100 || status > 599) {
		writeErr(w, http.StatusBadRequest, errors.New("monitor.invalid_filter"))
		return
	}
	if country != "" && country != "??" {
		if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
			writeErr(w, http.StatusBadRequest, errors.New("monitor.invalid_filter"))
			return
		}
	}
	from, to, err := s.requestActivityRange(r, time.Now())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.freshStats(r.Context())
	items := s.Stats.RequestActivityFiltered(r.Context(), domain, sitestats.RequestFilter{Country: country, Status: status, Spider: spider, Referrer: referrer}, from, to, intParam(r, "limit", 100, 200), s.monitorAllowedDomains(r))
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// The monitor uses a count of days; security uses an offset from today.
func (s *Server) requestActivityRange(r *http.Request, now time.Time) (time.Time, time.Time, error) {
	from, to, err := s.siteMonitorRange(r)
	if err != nil || !from.IsZero() {
		return from, to, err
	}
	loc := s.Stats.Loc
	if loc == nil {
		loc = time.Local
	}
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if r.URL.Query().Has("days") {
		from = today.AddDate(0, 0, -(intParam(r, "days", 1, 30) - 1))
		return from, now, nil
	}
	from = today.AddDate(0, 0, -intParam(r, "day", 0, 29))
	return from, from.AddDate(0, 0, 1), nil
}
