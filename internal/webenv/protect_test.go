package webenv

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProtectionConfig(t *testing.T) {
	e := &Env{Home: t.TempDir(), Protection: func() Protection {
		return Protection{
			Sites:     map[string]SiteProtect{"a.com": {On: true, FakeSpider: true, IDC: true, CC: 30}, "off.com": {}},
			Default:   SiteProtect{On: true},
			SpiderUA:  []string{"Googlebot"},
			CrawlerUA: []string{"Scrapy"},
			IDC:       []string{"3.0.0.0/9"},
			Rules: []EdgeRule{
				{Code: "wp-1002", All: true, Conds: []EdgeCond{{Field: "path", Op: "suffix", Values: []string{"/xmlrpc.php"}}}},
				{Code: "wp-1001", Conds: []EdgeCond{{Field: "path", Op: "prefix", Values: []string{"/wp-json/wp/v2/users"}}, {Field: "query", Op: "contains", Values: []string{"rest_route=/wp/v2/users"}}}},
				{Code: "c7", All: true, Conds: []EdgeCond{{Field: "body", Op: "contains", Values: []string{"give_title"}}, {Field: "path", Op: "prefix", Negate: true, Values: []string{"/wp-admin/"}}}},
				{Code: "c9", Detect: true, Conds: []EdgeCond{{Field: "ua", Op: "contains", Values: []string{"probe"}}}},
				{Code: "c10", Status: 404, Conds: []EdgeCond{{Field: "path", Op: "prefix", Values: []string{"/old"}}}},
				{Code: "c11", Status: 999, Conds: []EdgeCond{{Field: "path", Op: "prefix", Values: []string{"/x"}}}},
				{Code: "BAD CODE", Conds: []EdgeCond{{Field: "path", Op: "equals", Values: []string{"/x"}}}},
				{Code: "c8", Conds: []EdgeCond{{Field: "host", Op: "equals", Values: []string{"/x"}}}},
			},
		}
	}}
	sites := []Site{{Domain: "a.com", Aliases: []string{"www.a.com"}}, {Domain: "off.com"}, {Domain: "new.com"}, {Domain: "pass.com", Passthrough: true, Upstream: "127.0.0.1:9"}}
	edge, err := e.edgeFiles(sites, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(edge["maps/prot_exact.map"]); got != "a.com ,on,fake,idc,\nnew.com ,on,\noff.com ,\npass.com ,\nwww.a.com ,on,fake,idc,\n" {
		t.Errorf("prot map = %q", got)
	}
	if got := string(edge["maps/cc_exact.map"]); got != "a.com 30\nwww.a.com 30\n" {
		t.Errorf("cc map = %q", got)
	}
	cfg := string(edge["haproxy.cfg"])
	d := e.EdgeDir()
	for _, want := range []string{
		"str(403:rule-wp-1002) if !blocked guard !web_allow !ip_allow !list_pass !acme { path -m end -i -f " + d + "/maps/rules/wp-1002_0.lst }",
		"str(403:rule-wp-1001) if !blocked guard !web_allow !ip_allow !list_pass !acme { path -m beg -i -f " + d + "/maps/rules/wp-1001_0.lst }",
		"str(403:rule-wp-1001) if !blocked guard !web_allow !ip_allow !list_pass !acme { query -m sub -i -f " + d + "/maps/rules/wp-1001_1.lst }",
		"{ req.body -m sub -i -f " + d + "/maps/rules/c7_0.lst } !{ path -m beg -i -f " + d + "/maps/rules/c7_1.lst }",
		"http-request wait-for-body time 15s", "stick-table type string len 320", "sc_http_req_rate(0),sub(txn.cc) gt 0",
		"use_backend be_web if blocked",
		"set-var(txn.detect) str(rule-c9) if !{ var(txn.detect) -m found } !blocked guard",
		"str(404:rule-c10) if", "str(403:rule-c11) if", "str(429:cc) if", "set-header X-Lmcwhm-Detect %[var(txn.detect)]", "http-request set-header X-Lmcwhm-Block %[var(txn.block)] if blocked",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("haproxy.cfg missing %q", want)
		}
	}
	if strings.Contains(cfg, "BAD CODE") || strings.Contains(cfg, "rule-c8") {
		t.Error("invalid rule rendered")
	}
	if string(edge["maps/rules/wp-1002_0.lst"]) != "/xmlrpc.php\n" || string(edge["maps/idc.lst"]) != "3.0.0.0/9\n" || string(edge["maps/spider_ua.lst"]) != "Googlebot\n" {
		t.Error("pattern files")
	}
	ng, _ := e.nginxFiles(sites)
	if v := string(ng["conf.d/a.com.conf"]); !strings.Contains(v, "if ($uri ~ ^/__lmcwhm_err/) {\n        break;") || strings.Index(v, "__lmcwhm_err/) {") > strings.Index(v, "$lmcwhm_block_status = 400") || !strings.Contains(v, "if ($lmcwhm_block_status = 429) {\n        return 429;") || !strings.Contains(v, "if ($lmcwhm_block_status = 404) {\n        return 404;") || !strings.Contains(v, "if ($lmcwhm_block_status = 444) {\n        return 444;") {
		t.Errorf("vhost does not answer edge blocks:\n%s", v)
	}
	if p := e.RulePreview(EdgeRule{Code: "new", All: true, Conds: []EdgeCond{{Field: "ua", Op: "regex", Values: []string{"bot"}}}}); !strings.Contains(p, "req.hdr(user-agent) -m reg -i") || !strings.Contains(p, "\nbot\n") {
		t.Errorf("preview %q", p)
	}
}

func TestCDNHeaders(t *testing.T) {
	e := &Env{Home: t.TempDir(), Protection: func() Protection {
		return Protection{Sites: map[string]SiteProtect{
			"a.com":   {CDN: true},
			"b.com":   {On: true, CDN: true},                                                           // same default list: same group
			"c.com":   {CDN: true, CDNHeaders: []CDNHeader{{Name: "X-Real-IP"}, {Name: "bad header"}}}, // invalid names dropped
			"off.com": {On: true},
		}}
	}}
	sites := []Site{{Domain: "a.com", Aliases: []string{"*.a.com"}}, {Domain: "b.com"}, {Domain: "c.com"}, {Domain: "off.com"}}
	edge, err := e.edgeFiles(sites, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(edge["maps/cdn_exact.map"]); got != "a.com 1\nb.com 1\nc.com 2\noff.com 0\n" {
		t.Fatalf("map:\n%s", got)
	}
	if got := string(edge["maps/cdn_wild.map"]); got != ".a.com 1\n" {
		t.Fatalf("wild:\n%s", got)
	}
	cfg := string(edge["haproxy.cfg"])
	for _, want := range []string{
		"set-var(txn.rip) req.hdr_ip(CF-Connecting-IP,-1) if { var(txn.via_cdn) -m bool } { var(txn.cdng) -m str 1 } !{ var(txn.rip) -m found } { req.fhdr_cnt(CF-Connecting-IP) eq 1 }",
		"set-var(txn.walk) req.hdr_ip(X-Forwarded-For,-1) if { var(txn.via_cdn) -m bool } { var(txn.cdng) -m str 1 }",
		"set-var(txn.rip) req.hdr_ip(X-Real-IP,-1) if { var(txn.via_cdn) -m bool } { var(txn.cdng) -m str 2 }",
		"http-request set-src var(txn.rip) if { var(txn.rip) -m found }",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("config lacks %q", want)
		}
	}
	if strings.Contains(cfg, "cdn_only") || strings.Contains(cfg, "bad header") {
		t.Error("cdn_only refusal or an invalid header in the config")
	}
	// The visitor address is settled before the IP lists are checked.
	if strings.Index(cfg, "set-src var(txn.rip)") > strings.Index(cfg, "http-request set-var(txn.block) str(403:ip)") {
		t.Error("CDN address applied after the block list")
	}
}

func TestCDNHeaderJSON(t *testing.T) {
	var p SiteProtect
	if err := json.Unmarshal([]byte(`{"cdn":true,"cdn_headers":["X-Real-IP",{"name":"True-Client-IP","remark":"Akamai"}]}`), &p); err != nil {
		t.Fatal(err)
	}
	if len(p.CDNHeaders) != 2 || p.CDNHeaders[0].Name != "X-Real-IP" || p.CDNHeaders[1].Remark != "Akamai" {
		t.Fatalf("%+v", p.CDNHeaders)
	}
	if !ValidHeaders(p.CDNHeaders) || ValidHeaders([]CDNHeader{{Name: "A"}, {Name: "a"}}) || ValidHeaders([]CDNHeader{{Name: "bad header"}}) {
		t.Error("ValidHeaders")
	}
}

func TestCrawlerIdentityAndCCIsolationConfig(t *testing.T) {
	e := &Env{Home: t.TempDir(), Protection: func() Protection {
		return Protection{Spiders: []SpiderGroup{{ID: "googlebot", UA: []string{"Googlebot"}, Ranges: []string{"192.0.2.0/24"}}, {ID: "bingbot", UA: []string{"bingbot"}}}}
	}}
	files, err := e.edgeFiles(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(files["haproxy.cfg"])
	if !strings.Contains(cfg, `set-var-fmt(txn.cc_key) "%[src]|%[var(txn.host)]"`) || !strings.Contains(cfg, "track-sc0 var(txn.cc_key) table st_cc") {
		t.Fatal("CC key is not host-specific")
	}
	for _, line := range strings.Split(cfg, "\n") {
		if strings.Contains(line, ":fake_spider)") && strings.Contains(line, "googlebot") {
			if strings.Contains(line, "!trusted") || !strings.Contains(line, "spider-googlebot-known.lst") || !strings.Contains(line, "!{ src -f "+e.EdgeDir()+"/maps/spider-googlebot-ip.lst }") {
				t.Fatalf("wrong ownership boundary: %s", line)
			}
		}
	}
	if len(files["maps/spider-bingbot-known.lst"]) != 0 {
		t.Fatal("missing provider data treated as known")
	}
	if len(files["maps/spider-googlebot-known.lst"]) == 0 {
		t.Fatal("live provider data ignored")
	}
}
