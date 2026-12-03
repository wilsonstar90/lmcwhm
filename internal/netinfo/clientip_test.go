package netinfo

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveRequest(t *testing.T) {
	tests := []struct {
		name       string
		peer       string
		cfip       string
		proto      string
		cfg        ProxyConfig
		wantPeer   string
		wantClient string
		trusted    bool
		secure     bool
	}{
		{name: "direct ignores header", peer: "198.51.100.8:1234", cfip: "203.0.113.5", proto: "https", wantPeer: "198.51.100.8", wantClient: "198.51.100.8"},
		{name: "cloudflare", peer: "172.64.1.2:443", cfip: "203.0.113.5", proto: "https", wantPeer: "172.64.1.2", wantClient: "203.0.113.5", trusted: true, secure: true},
		{name: "extra cloudflare range", peer: "192.0.2.4:443", cfip: "2001:db8::5", cfg: ProxyConfig{CloudflareRanges: []string{"192.0.2.0/24"}}, wantPeer: "192.0.2.4", wantClient: "2001:db8::5", trusted: true},
		{name: "invalid header", peer: "172.64.1.2:443", cfip: "203.0.113.5, 192.0.2.1", wantPeer: "172.64.1.2", wantClient: "", trusted: true},
		{name: "tunnel disabled", peer: "127.0.0.1:1234", cfip: "203.0.113.5", proto: "https", wantPeer: "127.0.0.1", wantClient: "127.0.0.1"},
		{name: "tunnel enabled", peer: "127.0.0.1:1234", cfip: "203.0.113.5", proto: "https", cfg: ProxyConfig{CloudflareTunnel: true}, wantPeer: "127.0.0.1", wantClient: "203.0.113.5", trusted: true, secure: true},
		{name: "mapped address", peer: "[::ffff:192.0.2.4]:1234", cfg: ProxyConfig{CloudflareRanges: []string{"192.0.2.4"}}, wantPeer: "192.0.2.4", wantClient: "", trusted: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "https://panel.example/", nil)
			r.TLS = nil
			r.RemoteAddr = tt.peer
			r.Header.Set("CF-Connecting-IP", tt.cfip)
			r.Header.Set("X-Forwarded-Proto", tt.proto)
			got := ResolveRequest(r, tt.cfg)
			if got.Peer != tt.wantPeer || got.Client != tt.wantClient || got.TrustedProxy != tt.trusted || got.ExternalTLS != tt.secure {
				t.Fatalf("got %+v, want peer=%s client=%s trusted=%v secure=%v", got, tt.wantPeer, tt.wantClient, tt.trusted, tt.secure)
			}
		})
	}
}

func TestTrustedProxyBoundaryAndChains(t *testing.T) {
	cfg := ProxyConfig{Ranges: []string{"192.0.2.0/24", "2001:db8::/32"}, Headers: []string{"X-Forwarded-For"}}
	cases := []struct {
		peer, xff, want string
		known           bool
	}{
		{"203.0.113.9:100", "198.51.100.1", "203.0.113.9", true},
		{"192.0.2.1:100", "203.0.113.8, 192.0.2.2", "203.0.113.8", true},
		{"192.0.2.1:100", "198.51.100.1, 203.0.113.8", "203.0.113.8", true},
		{"192.0.2.1:100", "198.51.100.1, invalid", "", false},
		{"192.0.2.1:100", "192.0.2.2", "", false},
		{"192.0.2.1:100", "::ffff:203.0.113.8, 2001:db8::1", "203.0.113.8", true},
		{"192.0.2.1:100", "fe80::1%zone", "", false},
		{"192.0.2.1:100", "203.0.113.8:1234, 192.0.2.2", "203.0.113.8", true},
		{"192.0.2.1:100", "[2001:db9::8], 192.0.2.2", "2001:db9::8", true},
		{"192.0.2.1:100", "[2001:db9::8]:1234", "", false},
		{"192.0.2.1:100", "203.0.113.8:65536", "", false},
		{"192.0.2.1:100", "", "", false},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Forwarded-For", tc.xff)
		got := ResolveRequest(r, cfg)
		if got.Known != tc.known || got.Client != tc.want {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:100"
	r.Header.Add("X-Forwarded-For", "203.0.113.8")
	r.Header.Add("X-Forwarded-For", "198.51.100.2")
	if got := ResolveRequest(r, cfg); got.Known {
		t.Fatal("ambiguous multi-line XFF", got)
	}
	r.RemoteAddr = "172.64.1.1:100"
	r.Header.Set("CF-Connecting-IP", "203.0.113.9")
	r.Header.Set("X-Forwarded-For", "198.51.100.4")
	if got := ResolveRequest(r, cfg); !got.Known || got.Client != "203.0.113.9" {
		t.Fatal("CF precedence", got)
	}
	r.Header.Add("CF-Connecting-IP", "203.0.113.10")
	if got := ResolveRequest(r, cfg); got.Known || got.Client != "" {
		t.Fatal("ambiguous CF visitor", got)
	}
}

func TestTunnelRequiresVisitorExceptHeaderlessLocal(t *testing.T) {
	cfg := ProxyConfig{CloudflareTunnel: true}
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	if a := ResolveRequest(r, cfg); !a.Known || a.Source != "local_peer" {
		t.Fatal(a)
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	if a := ResolveRequest(r, cfg); a.Known || a.Client != "" {
		t.Fatal("missing tunnel visitor accepted", a)
	}
	r.Header.Set("CF-Connecting-IP", "203.0.113.4")
	if a := ResolveRequest(r, cfg); !a.Known || a.Client != "203.0.113.4" {
		t.Fatal(a)
	}
}

func TestProxyHopBound(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	cfg := ProxyConfig{Ranges: []string{"192.0.2.0/24"}, Headers: []string{"X-Forwarded-For"}}
	r.Header.Set("X-Forwarded-For", "203.0.113.8"+strings.Repeat(", 192.0.2.2", MaxProxyHops-1))
	if a := ResolveRequest(r, cfg); !a.Known || a.Client != "203.0.113.8" {
		t.Fatal(a)
	}
	r.Header.Set("X-Forwarded-For", r.Header.Get("X-Forwarded-For")+", 192.0.2.2")
	if a := ResolveRequest(r, cfg); a.Known {
		t.Fatal("overlong chain accepted", a)
	}
}
