package cfdns

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const unifiedAllowRef = "lmcwhm_unified_allow"
const unifiedBlockRef = "lmcwhm_unified_block"
const customPhase = "http_request_firewall_custom"

type UAPattern struct{ Match, Value string }
type PolicyRule struct {
	ID          string            `json:"id,omitempty"`
	Ref         string            `json:"ref"`
	Description string            `json:"description"`
	Action      string            `json:"action"`
	Expression  string            `json:"expression"`
	Enabled     bool              `json:"enabled"`
	Parameters  map[string]any    `json:"action_parameters,omitempty"`
	Position    map[string]string `json:"position,omitempty"`
}
type PolicyRuleset struct {
	ID    string       `json:"id"`
	Rules []PolicyRule `json:"rules"`
}

func ipExpression(ips []string) (string, error) {
	values := map[string]bool{}
	for _, value := range ips {
		if a, err := netip.ParseAddr(value); err == nil {
			values[a.Unmap().String()] = true
			continue
		}
		p, err := netip.ParsePrefix(value)
		if err != nil {
			return "", fmt.Errorf("cloudflare: invalid policy address")
		}
		values[p.Masked().String()] = true
	}
	var sorted []string
	for v := range values {
		sorted = append(sorted, v)
	}
	sort.Strings(sorted)
	if len(sorted) == 0 {
		return "false", nil
	}
	return "ip.src in {" + strings.Join(sorted, " ") + "}", nil
}

// CompileUnifiedPolicy never truncates a policy to a provider limit.
func CompileUnifiedPolicy(blocks, allows []string, uas []UAPattern) ([]PolicyRule, error) {
	allow, err := ipExpression(allows)
	if err != nil {
		return nil, err
	}
	block, err := ipExpression(blocks)
	if err != nil {
		return nil, err
	}
	parts := []string{allow}
	for _, ua := range uas {
		var expr string
		switch ua.Match {
		case "contains":
			expr = "lower(http.user_agent) contains " + strconv.Quote(strings.ToLower(ua.Value))
		case "prefix":
			expr = "starts_with(lower(http.user_agent), " + strconv.Quote(strings.ToLower(ua.Value)) + ")"
		case "regex":
			expr = "http.user_agent matches " + strconv.Quote("(?i)"+ua.Value)
		default:
			return nil, fmt.Errorf("cloudflare: unsupported UA match %q", ua.Match)
		}
		parts = append(parts, expr)
	}
	allow = "(" + strings.Join(parts, " or ") + ")"
	block = "(" + block + ") and not " + allow
	if len(allow) > 4096 || len(block) > 4096 {
		return nil, fmt.Errorf("cloudflare: unified expression exceeds 4096 bytes; no policy was truncated")
	}
	return []PolicyRule{
		{Ref: unifiedAllowRef, Description: "lmcwhm unified manual IP / UA whitelist", Action: "skip", Expression: allow, Enabled: true,
			Parameters: map[string]any{"ruleset": "current", "phases": []string{"http_ratelimit", "http_request_sbfm", "http_request_firewall_managed"}, "products": []string{"zoneLockdown", "uaBlock", "bic", "hot", "securityLevel", "rateLimit", "waf"}}},
		{Ref: unifiedBlockRef, Description: "lmcwhm unified manual IP blacklist", Action: "block", Expression: block, Enabled: true},
	}, nil
}

func (c *Client) UnifiedRules(ctx context.Context, zone string) (PolicyRuleset, error) {
	var r PolicyRuleset
	err := c.do(ctx, "GET", "/zones/"+url.PathEscape(zone)+"/rulesets/phases/"+customPhase+"/entrypoint", nil, &r)
	return r, err
}

// PolicyHash excludes provider IDs and descriptions while retaining ordering.
func PolicyHash(rules []PolicyRule) string {
	copy := append([]PolicyRule{}, rules...)
	for i := range copy {
		copy[i].ID = ""
		copy[i].Description = ""
		copy[i].Position = nil
	}
	b, _ := json.Marshal(copy)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func ruleEqual(a, b PolicyRule) bool {
	x, _ := json.Marshal(a.Parameters)
	y, _ := json.Marshal(b.Parameters)
	return a.Ref == b.Ref && a.Action == b.Action && a.Expression == b.Expression && a.Enabled == b.Enabled && string(x) == string(y)
}
func verifyUnified(actual PolicyRuleset, want []PolicyRule) error {
	if len(actual.Rules) < len(want) {
		return fmt.Errorf("cloudflare: unified rules missing")
	}
	for i, w := range want {
		if !ruleEqual(actual.Rules[i], w) {
			return fmt.Errorf("cloudflare: unified rule content/order mismatch: %s", w.Ref)
		}
	}
	for _, r := range actual.Rules[len(want):] {
		if r.Ref == unifiedAllowRef || r.Ref == unifiedBlockRef {
			return fmt.Errorf("cloudflare: duplicate unified rule")
		}
	}
	return nil
}
func (c *Client) VerifyUnifiedPolicy(ctx context.Context, zone string, want []PolicyRule) error {
	r, err := c.UnifiedRules(ctx, zone)
	if err != nil {
		return err
	}
	return verifyUnified(r, want)
}

// SyncUnifiedPolicy only mutates the two rules owned by this integration.
// Other rules are retained. Legacy owned IP Access rules are removed only
// after the conditional replacement has been read back successfully.
func (c *Client) SyncUnifiedPolicy(ctx context.Context, zone string, want []PolicyRule) error {
	r, err := c.UnifiedRules(ctx, zone)
	base := "/zones/" + url.PathEscape(zone) + "/rulesets"
	if err != nil {
		var httpErr *HTTPError
		if !errors.As(err, &httpErr) || httpErr.Status != 404 {
			return err
		}
		body := map[string]any{"name": "lmcwhm HTTP policy", "kind": "zone", "phase": customPhase, "rules": want}
		if err = c.do(ctx, "POST", base, body, &r); err != nil {
			return err
		}
	} else if verifyUnified(r, want) != nil {
		// Install the block first, then the allow at the front. The block's own
		// expression already excludes all whitelist matches during the transition.
		for i := len(want) - 1; i >= 0; i-- {
			w := want[i]
			var found []PolicyRule
			for _, x := range r.Rules {
				if x.Ref == w.Ref {
					found = append(found, x)
				}
			}
			if len(found) > 1 {
				return fmt.Errorf("cloudflare: duplicate owned rule %s", w.Ref)
			}
			w.Position = map[string]string{"before": ""}
			method, path := "POST", base+"/"+url.PathEscape(r.ID)+"/rules"
			if len(found) == 1 {
				method = "PATCH"
				path += "/" + url.PathEscape(found[0].ID)
			}
			if err = c.do(ctx, method, path, w, nil); err != nil {
				return err
			}
		}
	}
	if err = c.VerifyUnifiedPolicy(ctx, zone, want); err != nil {
		return err
	}
	if _, _, _, err = c.SyncAccess(ctx, zone, nil, nil); err != nil {
		return err
	}
	return c.VerifyAccess(ctx, zone, nil, nil)
}
