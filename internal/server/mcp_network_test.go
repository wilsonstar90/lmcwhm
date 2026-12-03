package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/apitoken"
	"github.com/wilsonstar90/lmcwhm/internal/cfdns"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
	"github.com/wilsonstar90/lmcwhm/internal/geoip"
	"github.com/wilsonstar90/lmcwhm/internal/linode"
	"github.com/wilsonstar90/lmcwhm/internal/mcp"
	"github.com/wilsonstar90/lmcwhm/internal/secevents"
	"github.com/wilsonstar90/lmcwhm/internal/secrets"
	"github.com/wilsonstar90/lmcwhm/internal/webcfg"
)

func networkEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, nil)
	box, err := secrets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := e.srv.Deps
	deps.Firewall = firewall.New(deps.Store, box, nil)
	deps.GeoIP = geoip.New(t.TempDir())
	deps.Events = secevents.New(deps.Store, t.TempDir(), "")
	deps.Web = webcfg.New(deps.Store, box)
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	e.ts.Close()
	e.srv = s
	e.ts = httptest.NewServer(s.handler())
	t.Cleanup(e.ts.Close)
	return e
}
func TestMCPNetworkReadCoverage(t *testing.T) {
	e := networkEnv(t)
	ctx := context.Background()
	_, token, err := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "synthetic-read", Scope: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.srv.Store.DB.Exec(`INSERT INTO fw_ips(ip,list,source,remark,expires_at,created_at) VALUES('198.51.100.0/24','block','manual','manual reason',0,1),('2001:db8::/32','trust','feed:googlebot','crawler range',0,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err = e.srv.Store.DB.Exec(`INSERT INTO sec_events(time,ip,source,action,rule,message) VALUES(?,'198.51.100.7','waf','blocked','942100','synthetic matched rule')`, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err = e.srv.Firewall.SavePattern(ctx, firewall.Pattern{Kind: "ua", List: "block", Value: "SyntheticBot", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	inv := mcpStructured(t, e.mcpTool(token, "ip_investigation", map[string]any{"ip": "198.51.100.7", "limit": 1}))
	if !strings.Contains(mustMarshal(inv), "manual reason") || !strings.Contains(mustMarshal(inv), "942100") {
		t.Fatalf("missing policy/event evidence: %v", inv)
	}
	if inv["geoip_database"].(map[string]any)["built"].(float64) != 0 {
		t.Fatal("missing database misrepresented")
	}
	entries := mcpStructured(t, e.mcpTool(token, "list_ip_entries", map[string]any{"list": "trust", "source": "feed:googlebot"}))
	if entries["total"] != float64(1) {
		t.Fatalf("trust entries: %v", entries)
	}
	geo := mcpStructured(t, e.mcpTool(token, "ip_geolocation", map[string]any{"ips": []string{"127.0.0.1", "::ffff:192.0.2.1"}}))
	if geo["items"].(map[string]any)["127.0.0.1"].(map[string]any)["private"] != true {
		t.Fatal("private lookup missing")
	}
	events := mcpStructured(t, e.mcpTool(token, "security_events", map[string]any{"ip": "198.51.100.7", "source": "waf", "limit": 1}))
	if events["page"].(map[string]any)["total"] != float64(1) {
		t.Fatalf("events: %v", events)
	}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{{"ip_geolocation", map[string]any{"ips": []string{"bad"}}}, {"list_ip_entries", map[string]any{"list": "bad"}}, {"ip_investigation", map[string]any{"ip": "bad"}}, {"security_events", map[string]any{"offset": -1}}} {
		if result := e.mcpTool(token, tc.name, tc.args); result["isError"] != true {
			t.Fatalf("invalid args accepted: %s", tc.name)
		}
	}
	for _, tool := range e.srv.MCP.Tools(mcp.ScopeRead) {
		if tool.Name == "ip_geolocation" && tool.Destructive {
			t.Fatal("read lookup is destructive")
		}
	}
	for _, path := range []string{"/firewall/ips/all", "/security/ip-status", "/firewall/policy"} {
		args := map[string]any{"path": path}
		if strings.HasSuffix(path, "ip-status") {
			args["query"] = map[string]string{"ips": "198.51.100.7"}
		}
		if got := mcpStructured(t, e.mcpTool(token, "call_api", args))["status"]; got != float64(200) {
			t.Fatalf("route %s without Stats: %v", path, got)
		}
	}
	result := e.mcpTool(token, "call_api", map[string]any{"method": "POST", "path": "/firewall/ips", "body": map[string]any{"ip": "198.51.100.8", "list": "block"}})
	if result["isError"] != true {
		t.Fatal("read token could modify lists")
	}
	var n int
	e.srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM fw_ips`).Scan(&n)
	if n != 2 {
		t.Fatalf("read tools modified IPs: %d", n)
	}
	// The write path still uses the existing handler, validation and audit.
	_, operator, _ := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "synthetic-operate", Scope: "operate"})
	saved := mcpStructured(t, e.mcpTool(operator, "call_api", map[string]any{"method": "POST", "path": "/firewall/ips", "body": map[string]any{"ip": "198.51.100.8", "list": "block", "remark": "synthetic MCP edit"}}))
	if saved["status"] != float64(200) {
		t.Fatalf("write failed: %v", saved)
	}
}
func TestMCPCloudRulesOnlyReadAndPaginate(t *testing.T) {
	e := networkEnv(t)
	ctx := context.Background()
	const zone = "0123456789abcdef0123456789abcdef"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("cloud mutation: %s", r.Method)
			http.Error(w, "unexpected write", 500)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/zones/") {
			if r.URL.Query().Get("page") == "9" {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"success":false,"errors":[{"code":9109,"message":"synthetic permission denied"}]}`)
				return
			}
			if r.URL.Query().Get("notes") != "" {
				t.Error("other administrators' rules were filtered out")
			}
			items := []map[string]any{}
			if r.URL.Query().Get("page") == "1" {
				items = append(items, map[string]any{"id": "other-owner-rule", "mode": "block", "notes": "created elsewhere", "configuration": map[string]string{"target": "ip", "value": "198.51.100.8"}})
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "result": items})
			return
		}
		if r.URL.Path != "/networking/firewalls/9/rules" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"inbound":[{"action":"DROP","protocol":"TCP","label":"external-rule","addresses":{"ipv4":["198.51.100.8/32"]}}],"inbound_policy":"ACCEPT","outbound":[],"outbound_policy":"ACCEPT"}`)
	}))
	defer ts.Close()
	oldCF, oldLinode := cfdns.BaseURL, linode.BaseURL
	cfdns.BaseURL, linode.BaseURL = ts.URL, ts.URL
	t.Cleanup(func() { cfdns.BaseURL, linode.BaseURL = oldCF, oldLinode })
	if _, err := e.srv.Web.Update(ctx, func(c *webcfg.Config) { c.CFToken = "synthetic-cloud-token" }); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.Firewall.SaveCloud(ctx, func(c *firewall.Config) { c.LinodeToken = "synthetic-linode-token"; c.LinodeFirewall = 9 }); err != nil {
		t.Fatal(err)
	}
	_, token, _ := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "reader", Scope: "read"})
	for _, provider := range []string{"cloudflare", "linode"} {
		args := map[string]any{"provider": provider}
		if provider == "cloudflare" {
			args["zone_id"] = zone
			args["size"] = 1
		}
		result := mcpStructured(t, e.mcpTool(token, "cloud_firewall_rules", args))
		if result["status"] != float64(200) {
			t.Fatalf("cloud read: %v", result)
		}
		data := mustMarshal(result)
		if !strings.Contains(data, "rule") || strings.Contains(data, "synthetic-cloud-token") || strings.Contains(data, "synthetic-linode-token") {
			t.Fatalf("rules missing or secret leaked: %s", data)
		}
		if provider == "cloudflare" {
			if result["body"].(map[string]any)["next_page"] != float64(2) {
				t.Fatal("missing page continuation")
			}
			args["page"] = 2
			result = mcpStructured(t, e.mcpTool(token, "cloud_firewall_rules", args))
			if result["body"].(map[string]any)["next_page"] != float64(0) {
				t.Fatal("pagination did not finish")
			}
		}
	}
	// Both the generic route catalog and REST module permission expose the read endpoint.
	denied := mcpStructured(t, e.mcpTool(token, "cloud_firewall_rules", map[string]any{"provider": "cloudflare", "zone_id": zone, "page": 9}))
	if denied["status"] != float64(http.StatusBadGateway) || denied["ok"] != false || denied["body"].(map[string]any)["code"] != "fw.cloud_read_failed" {
		t.Fatalf("upstream failure became fake empty rules: %v", denied)
	}
	invalid := mcpStructured(t, e.mcpTool(token, "cloud_firewall_rules", map[string]any{"provider": "cloudflare", "zone_id": "../invalid"}))
	if invalid["status"] != float64(http.StatusBadRequest) {
		t.Fatalf("invalid cloud resource accepted: %v", invalid)
	}
	routes := mcpStructured(t, e.mcpTool(token, "list_api_endpoints", map[string]any{"search": "/firewall/cloud/rules"}))
	if routes["count"] != float64(1) {
		t.Fatalf("route discovery: %v", routes)
	}
}

func TestMCPScopedPolicyWriteAuthorization(t *testing.T) {
	e := networkEnv(t)
	ctx := context.Background()
	_, read, _ := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "synthetic-read", Scope: "read"})
	_, write, _ := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "synthetic-write", Scope: "operate"})
	args := map[string]any{"method": "POST", "path": "/firewall/exemptions", "body": map[string]any{"ip": "198.51.100.1", "scope": "autoban", "remark": "synthetic scope"}}
	if out := e.mcpTool(read, "call_api", args); out["isError"] != true {
		t.Fatal("read token wrote exemption")
	}
	out := mcpStructured(t, e.mcpTool(write, "call_api", args))
	if out["status"] != float64(410) {
		t.Fatal(out)
	}
	args["path"] = "/firewall/ips"
	args["body"] = map[string]any{"ip": "198.51.100.1", "list": "allow", "remark": "synthetic unified"}
	if out := e.mcpTool(read, "call_api", args); out["isError"] != true {
		t.Fatal("read token wrote unified allow")
	}
	out = mcpStructured(t, e.mcpTool(write, "call_api", args))
	if out["status"] != float64(200) {
		t.Fatal(out)
	}
	if !e.srv.Firewall.Allowed(ctx, "198.51.100.1") {
		t.Fatal("unified whitelist not active")
	}
	inv := mcpStructured(t, e.mcpTool(read, "ip_investigation", map[string]any{"ip": "198.51.100.1"}))
	if !strings.Contains(mustMarshal(inv), "synthetic unified") {
		t.Fatal("investigation hid unified policy")
	}

}

func TestMCPManualBanPreservesCallerSourceGuard(t *testing.T) {
	e := networkEnv(t)
	ctx := context.Background()
	_, token, err := e.srv.Tokens.Create(ctx, apitoken.Input{Name: "self-guard", Scope: "operate"})
	if err != nil {
		t.Fatal(err)
	}
	result := e.mcpTool(token, "ban_ip", map[string]any{"ip": "127.0.0.0/8"})
	if result["isError"] != true || !strings.Contains(mustMarshal(result), "fw.self_block") {
		t.Fatal(result)
	}
	var n int
	if err = e.srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM fw_ips WHERE list='block' AND source='manual'`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
