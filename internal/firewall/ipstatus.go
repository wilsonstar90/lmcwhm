package firewall

import (
	"context"
	"net/netip"
	"strings"
	"time"
)

type AddressMatch struct {
	IP         string `json:"ip"`
	List       string `json:"list"`
	Source     string `json:"source"`
	SourceName string `json:"source_name"`
	Remark     string `json:"remark"`
	ExpiresAt  int64  `json:"expires_at"`
	Effective  bool   `json:"effective"`
}

type AddressStatus struct {
	Status          string         `json:"status"` // block | allow | none (configured list decision)
	Reason          string         `json:"reason"`
	FirewallEnabled bool           `json:"firewall_enabled"`
	Matches         []AddressMatch `json:"matches"`
}

// AddressStatuses is read-only. Exact IP/prefix candidates use the fw_ips index
// instead of loading every feed range for each displayed address.
func (sv *Service) AddressStatuses(ctx context.Context, ips []string) (map[string]AddressStatus, error) {
	cfg, err := sv.Config(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, feed := range sv.FeedConfig(ctx).all() {
		names[feedSourcePfx+feed.ID] = feed.Name
	}
	self := sv.self()
	out := make(map[string]AddressStatus, len(ips))
	for _, ip := range ips {
		if _, ok := out[ip]; ok {
			continue
		}
		addr, err := netip.ParseAddr(ip)
		if err != nil {
			return nil, ErrBadIP
		}
		addr = addr.Unmap()
		args := []any{addr.String()}
		marks := []string{"?"}
		for bits := 0; bits <= addr.BitLen(); bits++ {
			args = append(args, netip.PrefixFrom(addr, bits).Masked().String())
			marks = append(marks, "?")
		}
		args = append(args, time.Now().Unix())
		rows, err := sv.st.DB.QueryContext(ctx, `SELECT id, ip, list, source, remark, expires_at, created_at FROM fw_ips WHERE ip IN (`+strings.Join(marks, ",")+`) AND (expires_at=0 OR expires_at>?) ORDER BY id DESC`, args...)
		if err != nil {
			return nil, err
		}
		var entries []IP
		for rows.Next() {
			var entry IP
			if err = rows.Scan(&entry.ID, &entry.IP, &entry.List, &entry.Source, &entry.Remark, &entry.ExpiresAt, &entry.CreatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			entries = append(entries, entry)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		cls := classifyIPs(entries, self)
		// Override networks may have been split around a narrower allow.
		relevant := cls.over[:0]
		for _, x := range cls.over {
			if p, _, err := NormIP(x.IP); err == nil && p.Contains(addr) {
				relevant = append(relevant, x)
			}
		}
		cls.over = relevant
		result := AddressStatus{Status: "none", FirewallEnabled: cfg.Enabled && sv.Available(), Matches: []AddressMatch{}}
		var effective []IP
		switch {
		case len(cls.over) > 0:
			result.Status, result.Reason, effective = "block", "manual", cls.over
		case len(cls.allow) > 0:
			result.Status, result.Reason, effective = "allow", "manual", cls.allow
		case len(cls.mblock) > 0:
			result.Status, result.Reason, effective = "block", "manual", cls.mblock
		default:
			for _, prefix := range self {
				if prefix.Contains(addr) {
					result.Status, result.Reason = "allow", "self"
					result.Matches = append(result.Matches, AddressMatch{IP: prefix.String(), List: "allow", Source: "system", SourceName: "Server address", Effective: true})
					break
				}
			}
			if result.Status == "none" {
				for _, entry := range entries {
					if entry.List == "trust" {
						effective = append(effective, entry)
					}
				}
				if len(effective) > 0 {
					result.Status, result.Reason = "allow", "trust"
				} else if len(cls.block) > 0 {
					result.Status, result.Reason, effective = "block", "automatic", cls.block
				}
			}
		}
		ids := map[int64]bool{}
		for _, entry := range effective {
			ids[entry.ID] = true
		}
		for _, entry := range entries {
			name := names[entry.Source]
			if name == "" {
				name = entry.Source
			}
			result.Matches = append(result.Matches, AddressMatch{IP: entry.IP, List: entry.List, Source: entry.Source, SourceName: name, Remark: entry.Remark, ExpiresAt: entry.ExpiresAt, Effective: ids[entry.ID]})
		}
		out[ip] = result
	}
	return out, nil
}
