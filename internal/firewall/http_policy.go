package firewall

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// HTTPPorts are panel-owned application entry points. Arbitrary forwarded
// services are not assumed to enforce our HTTP policy.
func (sv *Service) HTTPPorts() []int {
	ports := []int{80, 443}
	if sv.PanelPort != nil {
		if p := sv.PanelPort(); p > 0 && p <= 65535 && p != 80 && p != 443 {
			ports = append(ports, p)
		}
	}
	sort.Ints(ports)
	return ports
}

// Only IP-list drops are deferred, never explicit port rules/default policy.
// TCP matching the HTTP ports reaches the application, which can inspect UA.
func httpAwareDrops(lines, selector string, ports []int) string {
	var out strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(&out, "\t\tmeta l4proto != tcp %s\n", strings.TrimSpace(line))
		fmt.Fprintf(&out, "\t\tmeta l4proto tcp %s != { %s } %s\n", selector, joinInts(ports), strings.TrimSpace(line))
	}
	return out.String()
}

func (sv *Service) UAAllowed(ctx context.Context, ua string) (bool, error) {
	patterns, err := sv.Patterns(ctx, "ua", "allow")
	if err != nil {
		return false, err
	}
	for _, p := range patterns {
		if !p.Enabled {
			continue
		}
		switch p.Match {
		case "contains":
			if strings.Contains(strings.ToLower(ua), strings.ToLower(p.Value)) {
				return true, nil
			}
		case "prefix":
			if strings.HasPrefix(strings.ToLower(ua), strings.ToLower(p.Value)) {
				return true, nil
			}
		case "regex":
			r, err := regexp.Compile("(?i)" + p.Value)
			if err != nil {
				return false, err
			}
			if r.MatchString(ua) {
				return true, nil
			}
		}
	}
	return false, nil
}

// HTTPBlocked receives an already resolved visitor address, never raw headers.
// This is a firewall decision only; callers must still authenticate requests.
func (sv *Service) HTTPBlocked(ctx context.Context, ip, ua string) (bool, error) {
	allowed, err := sv.UAAllowed(ctx, ua)
	if err != nil || allowed {
		return false, err
	}
	statuses, err := sv.AddressStatuses(ctx, []string{ip})
	if err != nil {
		return false, err
	}
	return statuses[ip].Status == "block", nil
}

// ReconcileLists updates each independent executor even if another fails.
func (sv *Service) ReconcileLists(ctx context.Context) error {
	sv.listsChanged()
	sv.blocksChanged()
	c, err := sv.Config(ctx)
	if err != nil {
		return err
	}
	if !c.Enabled || !sv.Available() {
		return nil
	}
	return sv.install(ctx, c)
}
