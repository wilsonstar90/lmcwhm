package webenv

import (
	"bufio"
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestRealIPConfig(t *testing.T) {
	e := &Env{Home: t.TempDir(), CDN: func() CDN {
		return CDN{Cloudflare: []string{"104.16.0.0/13", "198.51.100.0/24"}, Ranges: []string{"203.0.113.7", "bad"}, Headers: []string{"X-Real-IP", "True-Client-IP"}}
	}}
	edge, err := e.edgeFiles(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := string(edge["haproxy.cfg"])
	for _, want := range []string{
		"http-request set-var(txn.via_cf) bool(1) if from_cf",
		"http-request set-var(txn.visitor) req.hdr_ip(CF-Connecting-IP,1) if { var(txn.via_cf) -m bool }",
		"http-request del-header CF-Connecting-IP if !{ var(txn.via_cf) -m bool }",
		"http-request set-var(txn.via_cdn) bool(1) if from_cdn !from_cf",
		"http-request set-var(txn.cip) req.hdr_ip(X-Real-IP,-1) if { var(txn.via_cdn) -m bool } !{ var(txn.cip) -m found }",
		"http-request set-var(txn.cip) req.hdr_ip(True-Client-IP,-1) if { var(txn.via_cdn) -m bool } !{ var(txn.cip) -m found }",
		"http-request set-src var(txn.cip) if { var(txn.cip) -m found }",
		"http-request set-var(txn.block) str(403:ip) if !blocked { src -f " + e.EdgeDir() + "/lists/block.lst } !trusted !ip_allow !ua_pass !ip_self !acme",
		"http-request set-var(txn.block) str(403:ip) if !blocked { src -f " + e.EdgeDir() + "/lists/mblock.lst } !ip_allow !ua_pass !acme",
		"http-request set-var(txn.allow) bool(true) if { src -f " + e.EdgeDir() + "/lists/allow.lst }",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("haproxy.cfg missing %q", want)
		}
	}
	// Both HTTP frontends must replace the incoming chain after resolving trusted
	// CDN headers. In particular, a loopback visitor must not let nginx recurse
	// into a client-supplied address appended before the real peer.
	if strings.Contains(cfg, "option forwardfor") || strings.Count(cfg, "http-request set-header X-Forwarded-For %[src]") != 2 {
		t.Fatal("edge must replace, rather than append to, incoming X-Forwarded-For")
	}
	if strings.Index(cfg, "set-src var(txn.cip)") > strings.Index(cfg, "set-header X-Forwarded-For %[src]") {
		t.Fatal("forwarded address was set before trusted CDN resolution")
	}
	// set-src must come before the blocks, which must come before routing.
	if i, j, k := strings.Index(cfg, "set-src"), strings.Index(cfg, "str(403:ip)"), strings.Index(cfg, "use_backend be_acme"); !(i < j && j < k) {
		t.Error("real-ip / deny / routing out of order")
	}
	cf := string(edge["maps/cdn_cf.lst"])
	if strings.Count(cf, "104.16.0.0/13") != 1 || !strings.Contains(cf, "198.51.100.0/24") || !strings.Contains(cf, "2606:4700::/32") {
		t.Errorf("cdn_cf.lst = %q", cf)
	}
	if got := string(edge["maps/cdn_custom.lst"]); got != "203.0.113.7/32\n" {
		t.Errorf("cdn_custom.lst = %q", got)
	}
	// Without custom ranges there is no custom header rule.
	e.CDN = func() CDN { return CDN{Headers: []string{"X-Real-IP"}} }
	edge, _ = e.edgeFiles(nil, nil)
	if strings.Contains(string(edge["haproxy.cfg"]), "from_cdn") {
		t.Error("custom CDN rule without ranges")
	}
	e.CDN = func() CDN { return CDN{Tunnel: true} }
	edge, _ = e.edgeFiles(nil, nil)
	cfg = string(edge["haproxy.cfg"])
	for _, want := range []string{"acl from_cf src 127.0.0.0/8", "acl from_cf src ::1", "acl cdn_peer var(txn.cdn_peer) -m bool"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("Tunnel config lacks %q", want)
		}
	}
}

type fakeCommands struct {
	mu    sync.Mutex
	items []string
}

func (f *fakeCommands) add(cmd string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = append(f.items, cmd)
}

func (f *fakeCommands) Contains(want string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.items, want)
}

func (f *fakeCommands) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = nil
}

func (f *fakeCommands) Len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.items)
}

func (f *fakeCommands) Last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.items) - 1; i >= 0; i-- {
		if f.items[i] != "quit" && f.items[i] != "prompt" {
			return f.items[i]
		}
	}
	return ""
}

func (f *fakeCommands) Snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.items...)
}

// fakeHAProxy answers the admin socket in prompt mode and records commands.
func fakeHAProxy(t *testing.T, sock string) *fakeCommands {
	t.Helper()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := &fakeCommands{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			r := bufio.NewScanner(c)
			for r.Scan() {
				cmd := r.Text()
				switch {
				case cmd == "prompt":
					c.Write([]byte("\n> "))
					continue
				case cmd == "quit":
					c.Close()
				case strings.HasPrefix(cmd, "prepare acl") || strings.HasPrefix(cmd, "prepare map"):
					c.Write([]byte("New version created: 7\n\n> "))
				case strings.Contains(cmd, "bogus"):
					c.Write([]byte("'add acl' expects two parameters\n\n> "))
				default:
					c.Write([]byte("\n> "))
				}
				got.add(cmd)
			}
		}
	}()
	return got
}

func TestSetLists(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lw") // unix socket paths are short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	e := &Env{Home: home}
	ctx := context.Background()
	// Not running: only the files.
	if err := e.SetLists(ctx, EdgeIPs{Block: []string{"192.0.2.1"}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(home, "edge", "run"), 0o755)
	got := fakeHAProxy(t, e.adminSock())
	block := filepath.Join(e.listsDir(), blockList)
	if err := e.SetLists(ctx, EdgeIPs{Block: []string{"192.0.2.2", "2001:db8::/48"}, Allow: []string{"198.51.100.0/24"}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"add acl @7 " + block + " 192.0.2.2", "add acl @7 " + block + " 2001:db8::/48", "commit acl @7 " + block,
		"add acl @7 " + filepath.Join(e.listsDir(), allowList) + " 198.51.100.0/24"} {
		if !got.Contains(want) {
			t.Errorf("missing %q in %q", want, got.Snapshot())
		}
	}
	if b, _ := os.ReadFile(block); string(b) != "192.0.2.2\n2001:db8::/48\n" {
		t.Errorf("block.lst = %q", b)
	}
	// A large change is a new version, committed at once.
	got.Reset()
	many := make([]string, 600)
	for i := range many {
		many[i] = "10.0." + itoa(i/250) + "." + itoa(i%250)
	}
	if err := e.SetLists(ctx, EdgeIPs{Block: many, Allow: []string{"198.51.100.0/24"}}); err != nil {
		t.Fatal(err)
	}
	if !got.Contains("prepare acl "+block) || !got.Contains("add acl @7 "+block+" 10.0.2.99") || !got.Contains("commit acl @7 "+block) {
		t.Errorf("versioned update: %q", got.Snapshot()[max(0, got.Len()-3):])
	}
	// HAProxy errors are reported.
	if err := e.SetLists(ctx, EdgeIPs{Block: []string{"bogus"}}); err == nil {
		t.Error("error answer not reported")
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestPatternLists(t *testing.T) {
	e := &Env{Home: t.TempDir(), Patterns: func() []PatternList {
		return []PatternList{{Kind: "ua", List: "block", Match: "contains", Values: []string{"sqlmap", "python-requests"}}}
	}}
	edge, err := e.edgeFiles(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(edge["maps/ua_block_contains.lst"]); got != "sqlmap\npython-requests\n" {
		t.Errorf("ua_block_contains.lst = %q", got)
	}
	if v, ok := edge["maps/url_allow_regex.lst"]; !ok || len(v) != 0 {
		t.Error("empty list file missing")
	}
	cfg := string(edge["haproxy.cfg"])
	for _, want := range []string{
		"acl list_block req.hdr(user-agent) -m sub -i -f " + e.EdgeDir() + "/maps/ua_block_contains.lst",
		"acl list_pass path -m beg -i -f " + e.EdgeDir() + "/maps/url_allow_prefix.lst",
		"http-request set-var(txn.block) str(403:list) if !blocked list_block !list_pass !web_allow !ip_allow !acme",
		"http-request del-header X-Lmcwhm-Pass", "http-request set-header X-Lmcwhm-Pass 1 if list_pass || waf_allow", "http-request set-header X-Lmcwhm-Allow 1 if web_allow",
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("haproxy.cfg missing %q", want)
		}
	}
	if strings.Count(cfg, "acl list_block") != 12 { // 6 per frontend
		t.Errorf("list acls in both frontends: %d", strings.Count(cfg, "acl list_block"))
	}
}

func TestSetListsRetriesAfterRuntimeFailure(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lw")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	e := &Env{Home: home}
	ctx := context.Background()
	os.MkdirAll(filepath.Dir(e.adminSock()), 0700)
	os.WriteFile(e.adminSock(), nil, 0600)
	x := EdgeIPs{Block: []string{"192.0.2.30"}}
	if err := e.SetLists(ctx, x); err == nil {
		t.Fatal("expected failed socket connection")
	}
	os.Remove(e.adminSock())
	got := fakeHAProxy(t, e.adminSock())
	if err := e.SetLists(ctx, x); err != nil {
		t.Fatal(err)
	}
	block := filepath.Join(e.listsDir(), blockList)
	if !got.Contains("add acl @7 "+block+" 192.0.2.30") || !got.Contains("commit acl @7 "+block) {
		t.Fatal("retry did not reconcile runtime")
	}
	// Disk may already match while a restarted runtime does not.
	got.Reset()
	if err := e.SetLists(ctx, x); err != nil {
		t.Fatal(err)
	}
	if !got.Contains("commit acl @7 " + block) {
		t.Fatal("disk incorrectly used as runtime acknowledgement")
	}
}

func TestFailedACLStageNeverCommits(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	e := &Env{Home: home}
	if err := os.MkdirAll(filepath.Dir(e.adminSock()), 0755); err != nil {
		t.Fatal(err)
	}
	got := fakeHAProxy(t, e.adminSock())
	path := filepath.Join(e.listsDir(), blockList)
	if err := e.pushList(context.Background(), path, []string{"bogus"}); err == nil {
		t.Fatal("accepted rejected entry")
	}
	if got.Contains("commit acl @7 " + path) {
		t.Fatal("committed partial ACL after failed staging")
	}
}

func TestProxyMetadataPredicateStaysWithinParserLimit(t *testing.T) {
	e := &Env{Home: t.TempDir(), CDN: func() CDN {
		return CDN{Ranges: []string{"192.0.2.0/24"}, Headers: []string{"X-Real-IP", "True-Client-IP", "X-Custom-IP"}}
	}, Protection: func() Protection {
		return Protection{Sites: map[string]SiteProtect{"a.test": {CDN: true}, "b.test": {CDN: true, CDNHeaders: []CDNHeader{{Name: "X-Second-IP"}, {Name: "X-Third-IP"}}}}}
	}}
	files, err := e.edgeFiles([]Site{{Domain: "a.test"}, {Domain: "b.test"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(files["haproxy.cfg"]), "\n") {
		if strings.Contains(line, "txn.local_direct") && len(strings.Fields(line)) > 64 {
			t.Fatalf("metadata condition exceeds HAProxy parser limit: %s", line)
		}
	}
	for _, header := range []string{"CF-Connecting-IP", "X-Forwarded-Proto", "X-Custom-IP", "X-Second-IP", "X-Third-IP"} {
		if !strings.Contains(string(files["haproxy.cfg"]), "acl forwarded_metadata req.fhdr_cnt("+header+") gt 0") {
			t.Fatal("missing metadata header", header)
		}
	}
}
