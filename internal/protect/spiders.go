package protect

import "context"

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
	"OpenAI":          {"gptbot", "all_ai"},
	"OpenAI Search":   {"oai_searchbot", "all_ai"},
	"OpenAI User":     {"chatgpt_user", "all_ai"},
	"Anthropic":       {"claudebot", "all_ai"},
	"Perplexity":      {"perplexitybot", "all_ai"},
	"Perplexity User": {"perplexity_user", "all_ai"},
	"Facebook":        {"facebookbot"},
}

// SpiderTrust verifies a crawler against only its enabled trusted IP feeds.
func (sv *Service) SpiderTrust(ctx context.Context, name, ip string) string {
	if sv.fw == nil {
		return "unverified"
	}
	var ids []string
	enabled := map[string]bool{}
	for _, id := range sv.fw.FeedConfig(ctx).Enabled {
		enabled[id] = true
	}
	for _, id := range spiderFeedIDs[name] {
		if enabled[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "unverified"
	}
	ok, err := sv.fw.TrustedFeeds(ctx, ids, ip)
	if err != nil {
		return "unverified"
	}
	if ok {
		return "verified"
	}
	return "fake"
}
