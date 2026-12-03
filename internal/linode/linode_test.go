package linode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestApplyManaged(t *testing.T) {
	in := Rules{Inbound: []Rule{
		{Action: "ACCEPT", Protocol: "TCP", Ports: "22", Label: "ssh"},
		{Action: "DROP", Protocol: "TCP", Label: BlockLabel, Addresses: Addresses{IPv4: []string{"9.9.9.9/32"}}},
	}, InboundPolicy: "DROP"}
	out, over, _ := ApplyManaged(in, []string{"1.2.3.4", "2001:db8::1", "10.0.0.0/8"}, nil, "80,443,8888")
	if len(over) != 0 || len(out.Inbound) != 4 || out.InboundPolicy != "DROP" || out.OutboundPolicy != "ACCEPT" {
		t.Fatalf("%+v %v", out, over)
	}
	b := out.Inbound[0]
	if b.Label != BlockLabel || b.Action != "DROP" || fmt.Sprint(b.Addresses.IPv4) != "[1.2.3.4/32 10.0.0.0/8]" || fmt.Sprint(b.Addresses.IPv6) != "[2001:db8::1/128]" {
		t.Fatalf("block rule %+v", b)
	}
	if u := out.Inbound[1]; u.Label != BlockUDPLabel || u.Protocol != "UDP" || u.Action != "DROP" || fmt.Sprint(u.Addresses.IPv4) != fmt.Sprint(b.Addresses.IPv4) {
		t.Fatalf("udp block rule %+v", u)
	}
	if out.Inbound[2].Label != PortsLabel || out.Inbound[3].Label != "ssh" {
		t.Fatalf("order %+v", out.Inbound)
	}
	many := make([]string, 300)
	for i := range many {
		many[i] = fmt.Sprintf("10.0.%d.%d", i/250, i%250)
	}
	if _, over, _ := ApplyManaged(Rules{}, many, nil, ""); len(over) != 45 {
		t.Fatalf("overflow %d", len(over))
	}
	// Allowed addresses come first (and replace the previous allow rule).
	in.Inbound = append(in.Inbound, Rule{Action: "ACCEPT", Label: AllowLabel, Addresses: Addresses{IPv4: []string{"7.7.7.7/32"}}})
	out, _, _ = ApplyManaged(in, []string{"1.2.3.4", "203.0.113.5"}, []string{"203.0.113.5"}, "")
	if len(out.Inbound) != 5 || out.Inbound[0].Label != AllowLabel || out.Inbound[0].Action != "ACCEPT" || out.Inbound[1].Label != AllowUDPLabel ||
		fmt.Sprint(out.Inbound[0].Addresses.IPv4) != "[203.0.113.5/32]" || out.Inbound[2].Label != BlockLabel || out.Inbound[4].Label != "ssh" {
		t.Fatalf("allow rule %+v", out.Inbound)
	}
	// An address on both lists is allowed only.
	if fmt.Sprint(out.Inbound[2].Addresses.IPv4) != "[1.2.3.4/32]" {
		t.Fatalf("allowed address also blocked: %+v", out.Inbound[2])
	}
	// More than Linode's 25 rules is refused, not truncated.
	full := Rules{}
	for i := 0; i < 22; i++ {
		full.Inbound = append(full.Inbound, Rule{Action: "ACCEPT", Protocol: "TCP", Label: fmt.Sprintf("r%d", i)})
	}
	if _, _, err := ApplyManaged(full, []string{"1.2.3.4"}, []string{"5.6.7.8"}, ""); err != ErrTooManyRules {
		t.Fatalf("err = %v", err)
	}
}

func TestInstanceByIP(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"errors":[{"reason":"Invalid Token"}]}`)
			return
		}
		json.NewEncoder(w).Encode(page[Instance]{Pages: 1, Data: []Instance{
			{ID: 1, IPv4: []string{"192.0.2.1"}}, {ID: 2, IPv4: []string{"192.0.2.2"}, IPv6: "2001:db8::2/128"},
		}})
	}))
	defer ts.Close()
	BaseURL = ts.URL
	in, err := New("tok").InstanceByIP(context.Background(), "", "2001:db8::2")
	if err != nil || in.ID != 2 {
		t.Fatalf("%+v %v", in, err)
	}
	// Equivalent spellings match; a miss says what was tried.
	if in, err := New("tok").InstanceByIP(context.Background(), "2001:0db8:0000::0002"); err != nil || in.ID != 2 {
		t.Fatalf("non-canonical IPv6: %+v %v", in, err)
	}
	if in, err := New("tok").InstanceByIP(context.Background(), "::ffff:192.0.2.1"); err != nil || in.ID != 1 {
		t.Fatalf("v4-mapped: %+v %v", in, err)
	}
	if _, err := New("tok").InstanceByIP(context.Background(), "198.51.100.9", "bogus"); err == nil || !strings.Contains(err.Error(), "198.51.100.9") {
		t.Fatalf("miss: %v", err)
	}
	if _, err := New("bad").Firewalls(context.Background()); err == nil {
		t.Fatal("bad token accepted")
	}
}

func TestScopeHint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"errors":[{"reason":"Your OAuth token is not authorized to use this endpoint."}]}`))
	}))
	defer srv.Close()
	old := BaseURL
	BaseURL = srv.URL
	defer func() { BaseURL = old }()
	_, err := New("tok").Firewalls(context.Background())
	if err == nil || !strings.Contains(err.Error(), `"Firewalls: Read/Write"`) {
		t.Fatalf("firewalls: %v", err)
	}
	_, err = New("tok").InstanceByIP(context.Background(), "192.0.2.1")
	if err == nil || !strings.Contains(err.Error(), `"Linodes: Read/Write"`) {
		t.Fatalf("instances: %v", err)
	}
}

func TestManagedNestedCIDRPolicy(t *testing.T) {
	out, _, err := ApplyManaged(Rules{}, []string{"192.0.2.0/25", "192.0.2.17"}, []string{"192.0.2.0/24", "192.0.2.16/28"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for ip, want := range map[string]string{"192.0.2.1": "ACCEPT", "192.0.2.16": "ACCEPT", "192.0.2.17": "ACCEPT", "192.0.2.128": "ACCEPT"} {
		got := ""
		for _, r := range out.Inbound {
			if r.Protocol != "TCP" {
				continue
			}
			for _, v := range r.Addresses.IPv4 {
				if netip.MustParsePrefix(v).Contains(netip.MustParseAddr(ip)) {
					got = r.Action
					break
				}
			}
			if got != "" {
				break
			}
		}
		if got != want {
			t.Errorf("%s: %s != %s", ip, got, want)
		}
	}
}

func TestHTTPHandoffAndReadbackOrder(t *testing.T) {
	foreign := Rule{Label: "external", Action: "DROP", Protocol: "TCP", Ports: "1234"}
	original := Rules{Inbound: []Rule{foreign}, InboundPolicy: "DROP", OutboundPolicy: "ACCEPT"}
	out, _, err := ApplyManagedHTTP(original, []string{"192.0.2.1"}, []string{"198.51.100.0/24"}, "22", "80,443,8443")
	if err != nil {
		t.Fatal(err)
	}
	if out.Inbound[0].Label != AllowLabel || out.Inbound[2].Label != BlockLabel || out.Inbound[2].Ports != "1-79,81-442,444-8442,8444-65535" || out.Inbound[len(out.Inbound)-1].Label != "external" {
		t.Fatal(out)
	}
	for _, rule := range out.Inbound {
		if rule.Label == "lmcwhm-http-ingress" {
			t.Fatal("HTTP handoff must not open ports")
		}
	}
	if original.Inbound[0].Label != "external" {
		t.Fatal("input rules mutated")
	}
	changed := out
	changed.Inbound = append([]Rule{foreign}, out.Inbound[:len(out.Inbound)-1]...)
	if ManagedEqual(changed, out) {
		t.Fatal("external rule moved ahead of managed rules but verified")
	}
	changed = out
	changed.Inbound = append([]Rule{}, out.Inbound...)
	changed.Inbound[0].Ports = "80"
	if ManagedEqual(changed, out) {
		t.Fatal("lost HTTP ports verified")
	}
}
