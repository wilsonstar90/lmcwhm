package webenv

import (
	"strings"
	"testing"
)

func TestStopExceptionsKeepRoutesAndSecurity(t *testing.T) {
	e := &Env{Home: t.TempDir(), WWWLogs: "/www/wwwlogs", GRPC: func() bool { return true }, WAF: func() WAFSettings { return WAFSettings{Enabled: true} }}
	cases := []Site{
		{Domain: "php.test", Type: "php", PHPVersion: "8.3", Root: "/www/php"},
		{Domain: "static.test", Type: "static", Root: "/www/static"},
		{Domain: "proxy.test", Type: "proxy", Upstream: "http://127.0.0.1:3000"},
		{Domain: "rpc.test", Type: "proxy", Upstream: "grpc://127.0.0.1:3001"},
		{Domain: "redirect.test", Type: "static", Redirect: "https://example.test", RedirectCode: 302},
	}
	for i := range cases {
		cases[i].Stopped = true
		cases[i].HasCert, cases[i].ForceHTTPS, cases[i].HSTS = true, true, true
		cases[i].StopHTML = "<h1>" + cases[i].Domain + "</h1>"
		cases[i].StopAllowIPs = []string{"203.0.113.7", "2001:db8::/64"}
		cases[i].Advanced = Advanced{Varnish: true, DenyUA: []string{"badbot"}, DenyIPs: []string{"198.51.100.4"}}
	}
	edge, err := e.edgeFiles(cases, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"maps/force_https_exact.map", "maps/hsts_exact.map"} {
		if !strings.Contains(string(edge[key]), "php.test 1") {
			t.Errorf("pause exceptions lost HTTPS policy: %s", key)
		}
	}
	files, err := e.nginxFiles(cases)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range cases {
		v := string(files["conf.d/"+s.Domain+".conf"])
		for _, want := range []string{"geo $" + zone("stop_ip", s.Domain), "203.0.113.7 0;", "2001:db8::/64 0;", "map $uri", "volatile;", "return 503;", "ssi off;", "private, no-store", "proxy_hide_header Cache-Control;", "if ($lmcwhm_block_status", "198.51.100.4 0;", "$http_user_agent"} {
			if !strings.Contains(v, want) {
				t.Errorf("%s missing %q", s.Domain, want)
			}
		}
		if string(files["errors/"+zone("stop", s.Domain)+".html"]) != s.StopHTML {
			t.Fatal("custom HTML shared or missing")
		}
		if s.cached() {
			t.Fatal("pause exception content could enter Varnish")
		}
		if strings.Contains(v, "expires 7d;") {
			t.Fatal("paused static assets must not be publicly cached")
		}
	}
	for host, want := range map[string]string{"php.test": "fastcgi_pass php83_busy;", "static.test": "try_files $uri $uri/ =404;", "proxy.test": "proxy_pass http://127.0.0.1:3000;", "rpc.test": "grpc_pass grpc://127.0.0.1:3001;", "redirect.test": "return 302 https://example.test;"} {
		if !strings.Contains(string(files["conf.d/"+host+".conf"]), want) {
			t.Errorf("%s lost its normal route (%s)", host, want)
		}
	}
	// Global client-address handling stays on the trusted loopback edge path.
	main := string(files["nginx.conf"])
	if !strings.Contains(main, "set_real_ip_from 127.0.0.1;") || !strings.Contains(main, "real_ip_header X-Forwarded-For;") {
		t.Fatal("trusted real-IP resolution missing")
	}
}

func TestStop404ExceptionsAndDisabledGRPC(t *testing.T) {
	e := &Env{Home: t.TempDir()}
	sites := []Site{{Domain: "plain.test", Type: "static", Stopped: true, StopAllowIPs: []string{"203.0.113.7"}}, {Domain: "off.test", Type: "proxy", Upstream: "grpc://127.0.0.1:3000", Stopped: true, StopAllowIPs: []string{"203.0.113.7"}}}
	f, err := e.nginxFiles(sites)
	if err != nil {
		t.Fatal(err)
	}
	v := string(f["conf.d/plain.test.conf"])
	if !strings.Contains(v, "return 404;") || !strings.Contains(v, "try_files $uri $uri/ =404;") {
		t.Fatal("404 pause must preserve routes for exceptions")
	}
	v = string(f["conf.d/off.test.conf"])
	if strings.Contains(v, "geo $") || strings.Contains(v, "grpc_pass") || !strings.Contains(v, "return 404;") {
		t.Fatal("pause exceptions bypassed disabled gRPC")
	}
}
