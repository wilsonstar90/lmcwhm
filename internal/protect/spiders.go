package protect

import (
	"context"
	"sort"
	"strings"

	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/webenv"
)

var spiderFeedIDs = map[string][]string{
	"Google":          {"googlebot"},
	"Google special":  {"google_special"},
	"Bing":            {"bingbot"},
	"Baidu":           {"baidu"},
	"Yandex":          {"yandexbot"},
	"DuckDuckGo":      {"duckduckbot"},
	"Apple":           {"applebot"},
	"Sogou":           {"sogou"},
	"360":             {"so360"},
	"ByteDance":       {"toutiao"},
	"OpenAI":          {"gptbot"},
	"OpenAI Search":   {"oai_searchbot"},
	"OpenAI User":     {"chatgpt_user"},
	"Anthropic":       {"claudebot"},
	"Perplexity":      {"perplexitybot"},
	"Perplexity User": {"perplexity_user"},
	"Facebook":        {"facebookbot"},
}

// SpiderTrust verifies a crawler against only its enabled trusted IP feeds.
func (sv *Service) SpiderTrust(ctx context.Context, name, ip string) string {
	if sv.fw == nil {
		return "unverified"
	}
	enabled := map[string]bool{}
	for _, id := range sv.fw.FeedConfig(ctx).Enabled {
		enabled[id] = true
	}
	var ids []string
	for _, id := range spiderFeedIDs[name] {
		if enabled[id] {
			ids = append(ids, id)
		}
	}
	known, matched, err := sv.fw.TrustFeedState(ctx, ids, ip)
	if err != nil || !known {
		return "unverified"
	}
	if matched {
		return "verified"
	}
	return "fake"
}

// SpiderGroups keeps provider identity separate from generic trust. A mixed
// all-AI feed cannot prove which crawler owns an address. Missing or expired
// provider data leaves the identity unverified, never fake by itself.
func (sv *Service) SpiderGroups(ctx context.Context) []webenv.SpiderGroup {
	enabled := map[string]bool{}
	var entries []firewall.IP
	if sv.fw != nil {
		for _, id := range sv.fw.FeedConfig(ctx).Enabled {
			enabled[id] = true
		}
		entries, _ = sv.fw.IPs(ctx, "trust")
	}
	bySource := map[string][]string{}
	for _, x := range entries {
		bySource[x.Source] = append(bySource[x.Source], x.IP)
	}
	var ids []string
	for id := range spiderUA {
		if id != "all_ai" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := make([]webenv.SpiderGroup, 0, len(ids))
	for _, id := range ids {
		g := webenv.SpiderGroup{ID: strings.ReplaceAll(id, "_", "-"), UA: spiderUA[id]}
		if enabled[id] {
			g.Ranges = bySource["feed:"+id]
		}
		out = append(out, g)
	}
	return out
}
