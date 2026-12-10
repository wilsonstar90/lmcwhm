package webenv

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in native proxy test; binds disposable loopback ports and never uses Docker or a live panel.
func TestCustomRulesProxyIntegration(t *testing.T) {
	hap, nginx := os.Getenv("LMCWHM_TEST_HAPROXY"), os.Getenv("LMCWHM_TEST_NGINX")
	if hap == "" || nginx == "" {
		t.Skip("set test-only HAProxy and nginx binary paths to run native proxy integration")
	}
	root, err := os.MkdirTemp("/tmp", "lmcwhm-cr-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	e := &Env{Home: root}
	os.MkdirAll(filepath.Dir(e.adminSock()), 0700)
	os.MkdirAll(filepath.Join(root, "logs"), 0700)
	front, back := testPort(t), testPort(t)
	rule := func(id, action, path string) HTTPRule {
		r := httpRule(id, action)
		r.When.Values = []string{path}
		return r
	}
	one, two := rule("one", "block", "/one"), rule("two", "block", "/two")
	one.PageID = 1
	two.PageID = 2
	pass := rule("pass", "pass", "/legacy-pass")
	passBlocked := rule("passblocked", "pass", "/blacklisted")
	skip := rule("skip", "skip", "/legacy-skip")
	skip.Skip = []string{"waf"}
	redirect := rule("go", "redirect", "/go")
	redirect.Status = 302
	redirect.Redirect = "https://destination.example/landing"
	observe := rule("observe", "block", "/observe")
	observe.Mode = "observe"
	restricted := rule("site", "block", "/site")
	restricted.Sites = []string{"a.test"}
	iplist := rule("list", "block", "/list")
	iplist.When = HTTPExpression{All: []HTTPExpression{iplist.When, {Field: "ip_list", Op: "in", Values: []string{"named:partners"}}}}
	unknown := rule("unknown", "block", "/unknown")
	unknown.When = HTTPExpression{All: []HTTPExpression{unknown.When, {Not: &HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"named:missing"}}}}}
	expired := rule("expired", "block", "/expired")
	expired.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	country := rule("country", "block", "/country")
	country.When = HTTPExpression{All: []HTTPExpression{country.When, {Field: "ip_list", Op: "in", Values: []string{"country:HK"}}}}
	idc := rule("idc", "block", "/idc")
	idc.When = HTTPExpression{All: []HTTPExpression{idc.When, {Field: "ip_list", Op: "in", Values: []string{"idc:16509"}}}}
	negcountry := rule("negcountry", "block", "/negcountry")
	negcountry.When = HTTPExpression{All: []HTTPExpression{negcountry.When, {Not: &HTTPExpression{Field: "ip_list", Op: "in", Values: []string{"country:HK", "named:partners"}}}}}
	uri := rule("uri", "block", "/")
	uri.When = HTTPExpression{Field: "uri", Op: "equals", Values: []string{"/uri?b=2&a=1"}}
	fullHTTP := rule("fullhttp", "block", "/")
	fullHTTP.When = HTTPExpression{Field: "uri_full", Op: "equals", Values: []string{"http://a.test/full?x=1"}}
	fullHTTPS := rule("fullhttps", "block", "/")
	fullHTTPS.When = HTTPExpression{Field: "uri_full", Op: "equals", Values: []string{"https://a.test/secure?x=1"}}
	negFull := rule("negfull", "block", "/negfull")
	negFull.When = HTTPExpression{All: []HTTPExpression{negFull.When, {Not: &HTTPExpression{Field: "uri_full", Op: "equals", Values: []string{"https://a.test/negfull"}}}}}
	cookieValue := rule("cookievalue", "block", "/cookie-value")
	cookieValue.When = HTTPExpression{All: []HTTPExpression{cookieValue.When, {Field: "cookie", CookieName: "session", Op: "equals", Values: []string{"deny"}}}}
	cookieExists := rule("cookieexists", "block", "/cookie-exists")
	cookieExists.When = HTTPExpression{All: []HTTPExpression{cookieExists.When, {Field: "cookie", CookieName: "session", Op: "exists"}}}
	cookieMissing := rule("cookiemissing", "block", "/cookie-missing")
	cookieMissing.When = HTTPExpression{All: []HTTPExpression{cookieMissing.When, {Not: &HTTPExpression{Field: "cookie", CookieName: "session", Op: "exists"}}}}
	cookieEmpty := rule("cookieempty", "block", "/cookie-empty")
	cookieEmpty.When = HTTPExpression{All: []HTTPExpression{cookieEmpty.When, {Field: "cookie", CookieName: "session", Op: "equals", Values: []string{""}}}}
	cookieNot := rule("cookienot", "block", "/cookie-not")
	cookieNot.When = HTTPExpression{All: []HTTPExpression{cookieNot.When, {Not: &HTTPExpression{Field: "cookie", CookieName: "session", Op: "equals", Values: []string{"deny"}}}}}
	regexRule := rule("regex", "block", "/")
	regexRule.When = HTTPExpression{Field: "uri", Op: "regex", ValueSyntax: "cloudflare", Values: []string{`r"^/regex/\d+\.php$"`}}
	quoted := rule("quoted", "block", "/quoted")
	quoted.When = HTTPExpression{All: []HTTPExpression{quoted.When, {Field: "header", Header: "X-Example", Op: "equals", ValueSyntax: "cloudflare", Values: []string{`"a\"b"`}}}}
	hash := rule("hash", "block", "/hash")
	hash.When = HTTPExpression{All: []HTTPExpression{hash.When, {Field: "header", Header: "X-Example", Op: "equals", ValueSyntax: "cloudflare", Values: []string{`r"#tag"`}}}}
	space := rule("space", "block", "/space")
	space.When = HTTPExpression{All: []HTTPExpression{space.When, {Field: "header", Header: "X-Example", Op: "contains", ValueSyntax: "cloudflare", Values: []string{`" browser"`}}}}
	notEqual := rule("notequal", "block", "/not-equal")
	notEqual.When = HTTPExpression{All: []HTTPExpression{notEqual.When, {Field: "header", Header: "X-Example", Op: "equals", Negate: true, Values: []string{"allowed"}}}}
	notContains := rule("notcontains", "block", "/not-contains")
	notContains.When = HTTPExpression{All: []HTTPExpression{notContains.When, {Field: "header", Header: "X-Example", Op: "contains", Negate: true, Values: []string{"allowed"}}}}
	log := rule("log", "log", "/one")
	policy := HTTPRulePolicy{Rules: []HTTPRule{log, one, two, pass, passBlocked, skip, redirect, observe, restricted, iplist, unknown, expired, country, idc, negcountry, uri, fullHTTP, fullHTTPS, negFull, cookieValue, cookieExists, cookieMissing, cookieEmpty, cookieNot, regexRule, quoted, hash, space, notEqual, notContains}, Sources: map[string][]string{"named:partners": {"203.0.113.0/24", "2001:db8::/32"}}}
	policy.Geo = func(field string, values []string) ([]string, []string) {
		known := []string{"203.0.113.0/24", "198.51.100.0/24"}
		if field == "country" {
			return []string{"203.0.113.0/24"}, known
		}
		return []string{"198.51.100.0/24"}, known
	}
	e.CustomRules = func() (HTTPRulePolicy, error) { return policy, nil }
	compiled, err := compileCustom(e.EdgeDir(), policy)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range compiled.Files {
		path := filepath.Join(e.EdgeDir(), name)
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	errorsDir := filepath.Join(root, "errors")
	os.MkdirAll(errorsDir, 0700)
	os.WriteFile(filepath.Join(errorsDir, "p1.html"), []byte("page-one"), 0600)
	os.WriteFile(filepath.Join(errorsDir, "p2.html"), []byte("page-two"), 0600)
	responses, _ := e.customResponses()
	ngcfg := fmt.Sprintf(`daemon off;
master_process off;
pid %s/nginx.pid;
error_log %s/nginx-error.log;
events { worker_connections 64; }
http {
 access_log %s/access.log custom;
 log_format_placeholder
 map $http_x_lmcwhm_block $lmcwhm_block_status { "~^(?<code>[0-9]{3}):" $code; default ""; }
 server {
 listen 127.0.0.1:%d;
 server_name _;
 if ($uri ~ ^/__lmcwhm_err/) { break; }
 %s
 if ($lmcwhm_block_status = 403) { return 403; }
 location ^~ /__lmcwhm_err/ { internal; alias %s/; }
 location / { return 200 "origin|$http_x_lmcwhm_pass"; }
 }
}
`, root, root, root, back, customNginx(responses), errorsDir)
	ngcfg = strings.Replace(ngcfg, " access_log "+root+"/access.log custom;\n log_format_placeholder", ` log_format custom '$status "$http_x_lmcwhm_custom_matches"';`+"\n access_log "+root+"/access.log custom;", 1)
	ngpath := filepath.Join(root, "nginx.conf")
	os.WriteFile(ngpath, []byte(ngcfg), 0600)
	hapcfg := fmt.Sprintf(`global
 nbthread 1
 stats socket %s level admin
 maxconn 100
defaults
 mode http
 timeout connect 2s
 timeout client 5s
 timeout server 5s
frontend test
 bind 127.0.0.1:%d
 acl blocked var(txn.block) -m found
 acl ip_allow req.hdr(X-Test-Allow) -m str yes
 acl web_allow always_false
 acl list_pass always_false
 acl acme always_false
 acl cdn_peer req.hdr(X-Test-Proxy) -m str yes
 http-request del-header X-Lmcwhm-Custom
 http-request del-header X-Lmcwhm-Custom-Matches
 http-request del-header X-Lmcwhm-Pass
 http-request set-src req.hdr_ip(X-Test-IP) if { req.hdr(X-Test-IP) -m found }
 http-request set-var(txn.security_site) req.hdr(host)
 http-request set-var(txn.security_site) str(a.test) if { req.hdr(host) -m str www.a.test }
 http-request set-var(txn.host) req.hdr(host)
 http-request set-var(txn.prot) str(on)
 http-request set-var-fmt(txn.prot) ",on,observe," if { req.hdr(X-Test-Observe) -m str yes }
 http-request set-var(txn.block) str(403:ip) if { path_beg /blacklisted }
 %s
 http-request set-var(txn.block) str(403:legacy) if !blocked !{ var(txn.cr_skip_dedicated) -m bool } { path_beg /legacy }
 http-request set-header X-Lmcwhm-Block %%[var(txn.block)] if blocked
 default_backend origin
backend origin
 server origin 127.0.0.1:%d
`, e.adminSock(), front, compiled.Config, back)
	happath := filepath.Join(root, "haproxy.cfg")
	os.WriteFile(happath, []byte(hapcfg), 0600)
	for _, c := range [][]string{{hap, "-c", "-f", happath}, {nginx, "-t", "-p", root, "-c", ngpath}} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("proxy configuration rejected: %v\n%s", err, out)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	for _, c := range [][]string{{nginx, "-p", root, "-c", ngpath}, {hap, "-db", "-f", happath}} {
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		output, err := os.Create(filepath.Join(root, filepath.Base(c[0])+"-process.log"))
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stdout = output
		cmd.Stderr = output
		t.Cleanup(func() { output.Close() })
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(path, host, ip string, headers map[string]string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", front, path), nil)
		req.Host = host
		if ip != "" {
			req.Header.Set("X-Test-IP", ip)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body), res.Header
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", front), time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			a, _ := os.ReadFile(filepath.Join(root, "haproxy-process.log"))
			b, _ := os.ReadFile(filepath.Join(root, "nginx-process.log"))
			t.Fatalf("%v\nhaproxy: %s\nnginx: %s", err, a, b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, tc := range []struct {
		path, host, ip string
		status         int
		body           string
	}{
		{"/one", "a.test", "", 403, "page-one"}, {"/two", "a.test", "", 403, "page-two"}, {"/legacy-pass", "a.test", "", 200, "origin|1"}, {"/legacy-skip", "a.test", "", 403, "403"},
		{"/blacklisted", "a.test", "", 403, "403"},
		{"/observe", "a.test", "", 200, "origin|"}, {"/site", "b.test", "", 200, "origin|"}, {"/site", "www.a.test", "", 403, "403"},
		{"/list", "a.test", "203.0.113.9", 403, "403"}, {"/list", "a.test", "2001:db8::9", 403, "403"}, {"/list", "a.test", "198.51.100.1", 200, "origin|"},
		{"/country", "a.test", "203.0.113.9", 403, "403"}, {"/country", "a.test", "198.51.100.1", 200, "origin|"},
		{"/idc", "a.test", "198.51.100.1", 403, "403"}, {"/idc", "a.test", "203.0.113.9", 200, "origin|"},
		{"/negcountry", "a.test", "198.51.100.1", 403, "403"}, {"/negcountry", "a.test", "192.0.2.1", 200, "origin|"},
		{"/unknown", "a.test", "", 200, "origin|"}, {"/expired", "a.test", "", 200, "origin|"},
	} {
		status, body, _ := request(tc.path, tc.host, tc.ip, nil)
		if status != tc.status || !strings.Contains(body, tc.body) {
			t.Fatalf("%s %s: got %d %q", tc.host, tc.path, status, body)
		}
	}
	for _, tc := range []struct {
		path    string
		headers map[string]string
		status  int
	}{
		{"/regex/123.php", nil, 403}, {"/regex/abc.php", nil, 200}, {"/regex/123Xphp", nil, 200},
		{"/quoted", map[string]string{"X-Example": `a"b`}, 403},
		{"/hash", map[string]string{"X-Example": "#tag"}, 403}, {"/hash", map[string]string{"X-Example": "other"}, 200},
		{"/space", map[string]string{"X-Example": "mobile browser"}, 403}, {"/space", map[string]string{"X-Example": "mobilebrowser"}, 200},
		{"/not-equal", nil, 200}, {"/not-equal", map[string]string{"X-Example": "allowed"}, 200}, {"/not-equal", map[string]string{"X-Example": "other"}, 403},
		{"/not-contains", nil, 200}, {"/not-contains", map[string]string{"X-Example": "xallowedx"}, 200}, {"/not-contains", map[string]string{"X-Example": "other"}, 403},
		{"/uri?b=2&a=1", nil, 403}, {"/uri?a=1&b=2", nil, 200}, {"/uri?b=2%26a=1", nil, 200},
		{"/full?x=1", nil, 403}, {"/full?x=1", map[string]string{"X-Forwarded-Proto": "https"}, 403},
		{"/secure?x=1", map[string]string{"X-Forwarded-Proto": "https"}, 200},
		{"/secure?x=1", map[string]string{"X-Test-Proxy": "yes", "X-Forwarded-Proto": "HTTPS"}, 403},
		{"/secure?x=1", map[string]string{"X-Test-Proxy": "yes", "X-Forwarded-Proto": "https, http"}, 200},
		{"/negfull", map[string]string{"X-Test-Proxy": "yes"}, 200},
		{"/negfull", map[string]string{"X-Test-Proxy": "yes", "X-Forwarded-Proto": "invalid"}, 200},
		{"/cookie-value", map[string]string{"Cookie": "session=deny"}, 403},
		{"/cookie-value", map[string]string{"Cookie": "other_session=deny"}, 200},
		{"/cookie-value", map[string]string{"Cookie": "Session=deny"}, 200},
		{"/cookie-value", map[string]string{"Cookie": `other="x;session=deny"`}, 200},
		{"/cookie-value", map[string]string{"Cookie": "session=; session=deny"}, 200},
		{"/cookie-value", map[string]string{"Cookie": "session=deny; session=allow"}, 200},
		{"/cookie-value", map[string]string{"Cookie": "other=x,session=deny"}, 200},
		{"/cookie-exists", map[string]string{"Cookie": "other=x,session=deny"}, 200},
		{"/cookie-missing", map[string]string{"Cookie": "other=x,y"}, 200},
		{"/cookie-exists", nil, 200}, {"/cookie-exists", map[string]string{"Cookie": "session="}, 403},
		{"/cookie-missing", nil, 403}, {"/cookie-missing", map[string]string{"Cookie": "session="}, 200},
		{"/cookie-empty", nil, 200}, {"/cookie-empty", map[string]string{"Cookie": "session="}, 403},
		{"/cookie-empty", map[string]string{"Cookie": "session=value"}, 200},
		{"/cookie-not", nil, 200}, {"/cookie-not", map[string]string{"Cookie": "session=allow"}, 403},
		{"/cookie-not", map[string]string{"Cookie": "session=deny; session=allow"}, 200},
	} {
		status, body, _ := request(tc.path, "a.test", "", tc.headers)
		if status != tc.status {
			t.Fatalf("URI/cookie %s: got %d %q want %d", tc.path, status, body, tc.status)
		}
	}
	status, _, h := request("/go", "a.test", "", nil)
	if status != 302 || h.Get("Location") != redirect.Redirect {
		t.Fatal("redirect action", status, h)
	}
	status, body, _ := request("/normal", "a.test", "", map[string]string{"X-Lmcwhm-Custom": "onev1", "X-Lmcwhm-Pass": "1"})
	if status != 200 || body != "origin|" {
		t.Fatal("untrusted decision header accepted", status, body)
	}
	status, _, _ = request("/one", "a.test", "", map[string]string{"X-Test-Allow": "yes"})
	if status != 200 {
		t.Fatal("custom rule overrode earlier allow")
	}
	status, _, _ = request("/one", "a.test", "", map[string]string{"X-Test-Observe": "yes"})
	if status != 200 {
		t.Fatal("website observe still blocked")
	}
	status, _, _ = request("/__lmcwhm_rule/onev1", "a.test", "", nil)
	if status != 404 {
		t.Fatal("internal rule page is directly accessible", status)
	}
	policy.Sources["named:partners"] = nil
	if err = e.SetCustomRuleLists(context.Background()); err != nil {
		t.Fatal(err)
	}
	status, _, _ = request("/list", "a.test", "203.0.113.9", nil)
	if status != 200 {
		t.Fatal("IP list update did not reach running rule", status)
	}
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", back), nil)
	req.Header.Set("X-Lmcwhm-Custom", "redirect-unknownv9")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 503 {
		t.Fatal("unknown redirect revision reached origin", res.StatusCode)
	}
	logs, _ := os.ReadFile(filepath.Join(root, "access.log"))
	if !strings.Contains(string(logs), "logv1:log,onev1:block") {
		t.Fatalf("nonterminal match was lost: %s", logs)
	}
}
func testPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
