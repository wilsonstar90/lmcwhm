package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestRestrictedClientConnection(t *testing.T) {
	for _, tc := range []struct {
		want, name string
		allowed    bool
	}{
		{ClientChatGPT, "ChatGPT", true}, {ClientChatGPT, "codex-mcp-client", true},
		{ClientChatGPT, "Kimi Code", false}, {ClientKimi, "Kimi Code", true},
		{ClientKimi, "ChatGPT", false}, {ClientCodex, "codex-cli", true},
		{ClientCodex, "ChatGPT", false}, {ClientAny, "unknown-host", true},
		{ClientClaude, "Claude Code", true}, {ClientDeepSeek, "DeepSeek", true},
	} {
		t.Run(tc.want+"/"+tc.name, func(t *testing.T) {
			s := NewServer("test", "test", "")
			c := Caller{AllowedClient: tc.want, TokenID: 1, Scope: ScopeRead, IP: "192.0.2.1", UserAgent: "test-host"}
			params, _ := json.Marshal(map[string]any{"clientInfo": map[string]string{"name": tc.name}})
			check := func(method string, params json.RawMessage, allowed bool) {
				t.Helper()
				raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
				var r struct {
					Error *rpcError `json:"error"`
				}
				if err := json.Unmarshal(s.Handle(context.Background(), c, raw), &r); err != nil {
					t.Fatal(err)
				}
				if (r.Error == nil) != allowed {
					t.Fatalf("%s allowed=%v, error=%v", method, allowed, r.Error)
				}
			}
			check("initialize", params, tc.allowed)
			check("tools/list", json.RawMessage(`{}`), tc.allowed)
			if tc.allowed && tc.want != ClientAny {
				c.IP = "192.0.2.2"
				check("tools/list", json.RawMessage(`{}`), false)
			}
		})
	}
	if !ValidClient(ClientChatGPT) || !ValidClient(ClientCodex) || ValidClient("other") {
		t.Fatal("client validation")
	}
}
