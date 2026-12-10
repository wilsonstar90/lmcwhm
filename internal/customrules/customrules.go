// Package customrules owns independent, versioned HTTP rules and rule-only IP lists.
package customrules

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/geoip"
	"github.com/wilsonstar90/lmcwhm/internal/protect"
	"github.com/wilsonstar90/lmcwhm/internal/store"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

var ErrChanged = errors.New("customrules.changed")
var ErrReference = errors.New("customrules.invalid_reference")
var ErrVersion = errors.New("customrules.version_required")

type Service struct {
	geoMu      sync.Mutex
	geoVersion string
	geoCache   map[string][2][]string
	geoKnown   map[string][]string
	Store      *store.Store
	Firewall   *firewall.Service
	Geo        *geoip.DB
}
type Snapshot struct {
	ID     int64              `json:"id"`
	At     int64              `json:"at"`
	Before webenv.HTTPRuleset `json:"before"`
	After  webenv.HTTPRuleset `json:"after"`
}
type Stats struct {
	Hits int64 `json:"hits"`
	Last int64 `json:"last"`
}

func New(st *store.Store, fw *firewall.Service, geo *geoip.DB) *Service {
	return &Service{Store: st, Firewall: fw, Geo: geo}
}
func empty() webenv.HTTPRuleset {
	return webenv.HTTPRuleset{Rules: []webenv.HTTPRule{}, Lists: []webenv.HTTPIPList{}}
}
func canonical(set webenv.HTTPRuleset) webenv.HTTPRuleset {
	set.Rules = append([]webenv.HTTPRule{}, set.Rules...)
	set.Lists = append([]webenv.HTTPIPList{}, set.Lists...)
	for i := range set.Rules {
		if set.Rules[i].Sites == nil {
			set.Rules[i].Sites = []string{}
		}
	}
	for i := range set.Lists {
		if set.Lists[i].IPs == nil {
			set.Lists[i].IPs = []string{}
		}
	}
	return set
}

func Version(set webenv.HTTPRuleset) string {
	set = canonical(set)
	b, _ := json.Marshal(set)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (s *Service) Load(ctx context.Context) (webenv.HTTPRuleset, error) {
	set := empty()
	var raw string
	err := s.Store.DB.QueryRowContext(ctx, "SELECT document FROM custom_rules_state WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	err = json.Unmarshal([]byte(raw), &set)
	return canonical(set), err
}
func (s *Service) Sources(ctx context.Context, set webenv.HTTPRuleset) ([]webenv.HTTPSource, map[string][]string, error) {
	meta := []webenv.HTTPSource{{ID: "manual:block", Name: "Manual block", Applied: true}, {ID: "manual:allow", Name: "Manual allow", Applied: true}, {ID: "crowdsec", Name: "CrowdSec", Applied: true}, {ID: "list:trust", Name: "Trusted IPs", Applied: true}}
	values := map[string][]string{}
	known := map[string]bool{}
	for _, x := range meta {
		known[x.ID] = true
	}
	if s.Firewall != nil {
		cfg := s.Firewall.Feeds(ctx)
		enabled := map[string]bool{}
		for _, id := range cfg.Enabled {
			enabled[id] = true
		}
		for _, f := range append(append([]firewall.Feed{}, cfg.Catalog...), cfg.Custom...) {
			id := "feed:" + f.ID
			group := "feed"
			if f.Group == "search" || f.Group == "ai" || f.Group == "social" {
				group = "crawler"
			} else if f.Group == "cdn" {
				group = "cdn"
			}
			meta = append(meta, webenv.HTTPSource{ID: id, Name: f.Name, Applied: enabled[f.ID], Group: group})
			known[id] = true
		}
		ips, err := s.Firewall.IPs(ctx, "")
		if err != nil {
			return nil, nil, err
		}
		for _, x := range ips {
			id := x.Source
			if x.Source == "manual" {
				id = "manual:" + x.List
			}
			if x.List == "trust" {
				values["list:trust"] = append(values["list:trust"], x.IP)
			}
			if !known[id] {
				known[id] = true
				meta = append(meta, webenv.HTTPSource{ID: id, Name: id, Applied: true})
			}
			values[id] = append(values[id], x.IP)
		}
	}
	for _, l := range set.Lists {
		id := "named:" + l.ID
		meta = append(meta, webenv.HTTPSource{ID: id, Name: l.Name, Applied: false, Group: "named"})
		known[id] = true
		values[id] = l.IPs
	}
	for i := range meta {
		meta[i].Count = len(values[meta[i].ID])
		meta[i].Available = meta[i].Count > 0
		if meta[i].Group == "" {
			meta[i].Group = "system"
		}
	}
	geoAvailable, asnAvailable := false, false
	if s.Geo != nil {
		status := s.Geo.Status()
		geoAvailable = status.Built > 0
		asnAvailable = status.HasASN
	}
	for _, network := range protect.New(s.Store, s.Geo, s.Firewall).Settings(ctx).IDC {
		meta = append(meta, webenv.HTTPSource{ID: "idc:" + strconv.FormatUint(uint64(network.Number), 10), Name: network.Name, Group: "idc", Available: asnAvailable})
	}
	// Keep an explicitly referenced ASN addressable if the legacy IDC catalogue changes.
	idcIDs := map[string]bool{}
	for _, source := range meta {
		idcIDs[source.ID] = true
	}
	for _, rule := range set.Rules {
		_ = walk(rule.When, func(x webenv.HTTPExpression) error {
			if x.Field == "ip_list" {
				for _, id := range x.Values {
					if strings.HasPrefix(id, "idc:") && !idcIDs[id] {
						n, e := strconv.ParseUint(strings.TrimPrefix(id, "idc:"), 10, 32)
						if e == nil && n > 0 {
							meta = append(meta, webenv.HTTPSource{ID: id, Name: "AS" + strconv.FormatUint(n, 10), Group: "idc", Available: asnAvailable})
							idcIDs[id] = true
						}
					}
				}
			}
			return nil
		})
	}
	for _, code := range webenv.CountryCodes() {
		meta = append(meta, webenv.HTTPSource{ID: "country:" + code, Name: code, Group: "country", Available: geoAvailable})
	}
	return meta, values, nil
}
func walk(x webenv.HTTPExpression, fn func(webenv.HTTPExpression) error) error {
	if x.Field != "" {
		return fn(x)
	}
	if x.Not != nil {
		return walk(*x.Not, fn)
	}
	for _, c := range append(append([]webenv.HTTPExpression{}, x.All...), x.Any...) {
		if err := walk(c, fn); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) Validate(ctx context.Context, set webenv.HTTPRuleset) error {
	if err := webenv.ValidateHTTPRuleset(set); err != nil {
		return err
	}
	sources, _, err := s.Sources(ctx, set)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, src := range sources {
		known[src.ID] = true
	}
	for _, r := range set.Rules {
		for _, d := range r.Sites {
			var n int
			if err := s.Store.DB.QueryRowContext(ctx, "SELECT count(*) FROM sites WHERE domain=? AND passthrough=0", d).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				return ErrReference
			}
		}
		if r.PageID > 0 {
			var n int
			if err := s.Store.DB.QueryRowContext(ctx, "SELECT count(*) FROM error_pages WHERE id=?", r.PageID).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				return ErrReference
			}
		}
		if err := walk(r.When, func(x webenv.HTTPExpression) error {
			if x.Field == "ip_list" {
				for _, v := range x.Values {
					if !known[v] {
						return ErrReference
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	// Compile the entire tree during preview too, enforcing the bounded expansion.
	_, err = s.PolicyFrom(ctx, set)
	return err
}
func (s *Service) PolicyFrom(ctx context.Context, set webenv.HTTPRuleset) (webenv.HTTPRulePolicy, error) {
	_, values, err := s.Sources(ctx, set)
	if err != nil {
		return webenv.HTTPRulePolicy{}, err
	}
	p := webenv.HTTPRulePolicy{Sources: values, Geo: s.geoRanges}
	for _, r := range set.Rules {
		if r.Enabled {
			p.Rules = append(p.Rules, r)
		}
	}
	if err = webenv.CheckHTTPRulePolicy(p); err != nil {
		return p, err
	}
	return p, nil
}
func (s *Service) Policy(ctx context.Context) (webenv.HTTPRulePolicy, error) {
	set, err := s.Load(ctx)
	if err != nil {
		return webenv.HTTPRulePolicy{}, err
	}
	return s.PolicyFrom(ctx, set)
}
func (s *Service) Save(ctx context.Context, set webenv.HTTPRuleset, version string) (webenv.HTTPRuleset, error) {
	set = canonical(set)
	if version == "" {
		return set, ErrVersion
	}
	if err := s.Validate(ctx, set); err != nil {
		return set, err
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return set, err
	}
	defer tx.Rollback()
	old := empty()
	var raw string
	err = tx.QueryRowContext(ctx, "SELECT document FROM custom_rules_state WHERE id=1").Scan(&raw)
	if err == nil {
		if err = json.Unmarshal([]byte(raw), &old); err != nil {
			return set, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return set, err
	}
	if Version(old) != version {
		return set, ErrChanged
	}
	byID := map[string]webenv.HTTPRule{}
	for _, r := range old.Rules {
		byID[r.ID] = r
	}
	for i := range set.Rules {
		r := &set.Rules[i]
		before, ok := byID[r.ID]
		r.Revision = before.Revision
		if !ok || !reflect.DeepEqual(before, *r) {
			r.Revision++
		}
		if r.Revision < 1 {
			r.Revision = 1
		}
	}
	for _, rule := range set.Rules {
		if rule.PageID > 0 {
			var n int
			if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM error_pages WHERE id=?", rule.PageID).Scan(&n); err != nil {
				return set, err
			}
			if n != 1 {
				return set, ErrReference
			}
		}
	}
	before, _ := json.Marshal(old)
	after, _ := json.Marshal(set)
	if _, err = tx.ExecContext(ctx, "INSERT INTO custom_rules_state(id,document) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET document=excluded.document", string(after)); err != nil {
		return set, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO custom_rules_history(created_at,before_json,after_json) VALUES(?,?,?)", time.Now().Unix(), string(before), string(after)); err != nil {
		return set, err
	}
	return set, tx.Commit()
}
func (s *Service) History(ctx context.Context) ([]Snapshot, error) {
	rows, err := s.Store.DB.QueryContext(ctx, "SELECT id,created_at,before_json,after_json FROM custom_rules_history ORDER BY id DESC LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var x Snapshot
		var a, b string
		if err = rows.Scan(&x.ID, &x.At, &a, &b); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(a), &x.Before); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(b), &x.After); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Service) Stats(ctx context.Context) (map[string]Stats, error) {
	rows, err := s.Store.DB.QueryContext(ctx, "SELECT rule,count(*),max(time) FROM sec_events WHERE source='custom' GROUP BY rule")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Stats{}
	for rows.Next() {
		var token string
		var v Stats
		if err = rows.Scan(&token, &v.Hits, &v.Last); err != nil {
			return nil, err
		}
		i := strings.LastIndex(token, "v")
		if i < 1 {
			continue
		}
		id := token[:i]
		prev := out[id]
		prev.Hits += v.Hits
		prev.Last = max(prev.Last, v.Last)
		out[id] = prev
	}
	return out, rows.Err()
}
func (s *Service) geoRanges(field string, vs []string) (matching, known []string) {
	if s.Geo == nil {
		return nil, nil
	}
	status := s.Geo.Status()
	version := fmt.Sprintf("%s:%d:%d", status.Edition, status.Built, s.Geo.ASNBuilt())
	sorted := append([]string{}, vs...)
	sort.Strings(sorted)
	key := field + ":" + strings.Join(sorted, ",")
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	if s.geoVersion != version || s.geoCache == nil {
		s.geoVersion = version
		s.geoCache = map[string][2][]string{}
		s.geoKnown = map[string][]string{}
	}
	if cached, ok := s.geoCache[key]; ok {
		return cached[0], cached[1]
	}
	countries := map[string]bool{}
	asns := map[uint]bool{}
	for _, v := range vs {
		countries[v] = true
		n, _ := strconv.ParseUint(v, 10, 32)
		asns[uint(n)] = true
	}
	a, b := s.Geo.RuleRanges(field, countries, asns)
	for _, p := range a {
		matching = append(matching, p.String())
	}
	known = s.geoKnown[field]
	if known == nil {
		for _, p := range b {
			known = append(known, p.String())
		}
		s.geoKnown[field] = known
	}
	if len(s.geoCache) >= 128 {
		s.geoCache = map[string][2][]string{}
	}
	s.geoCache[key] = [2][]string{matching, known}
	return
}

// NormalizeIP is shared by import clients that want canonical CIDRs.
func NormalizeIP(v string) (string, error) {
	if a, e := netip.ParseAddr(v); e == nil {
		return a.Unmap().String(), nil
	}
	p, e := netip.ParsePrefix(v)
	if e != nil {
		return "", e
	}
	return p.Masked().String(), nil
}

// Restore is an internal failed-apply rollback; reviewed user restores use Save.
func (s *Service) Restore(ctx context.Context, set webenv.HTTPRuleset, expected string) error {
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string
	if err = tx.QueryRowContext(ctx, "SELECT document FROM custom_rules_state WHERE id=1").Scan(&raw); err != nil {
		return err
	}
	var current webenv.HTTPRuleset
	if err = json.Unmarshal([]byte(raw), &current); err != nil {
		return err
	}
	if Version(current) != expected {
		return ErrChanged
	}
	b, _ := json.Marshal(set)
	if _, err = tx.ExecContext(ctx, "UPDATE custom_rules_state SET document=? WHERE id=1", string(b)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO custom_rules_history(created_at,before_json,after_json) VALUES(?,?,?)", time.Now().Unix(), raw, string(b)); err != nil {
		return err
	}
	return tx.Commit()
}
