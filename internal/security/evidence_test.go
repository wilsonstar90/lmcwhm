package security

import (
	"encoding/json"
	"testing"
)

func TestWAFDecisionIndependentOfPublicStatus(t *testing.T) {
	for _, tc := range []struct {
		name, engine, rule, edge string
		status                   int
		blocked                  bool
	}{
		{"ordinary forbidden", "Enabled", "", "", 403, false},
		{"detection only", "DetectionOnly", "949110", "", 403, false},
		{"legacy unknown mode", "", "949110", "", 403, false},
		{"nonblocking match", "Enabled", "942100", "", 403, false},
		{"CRS intervention", "Enabled", "949110", "", 403, true},
		{"custom not found response", "Enabled", "949110", "", 404, true},
		{"custom error response", "Enabled", "959100", "", 503, true},
		{"edge denial already counted", "Enabled", "949110", "404:ip", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := map[string]any{"client_ip": "192.0.2.5", "producer": map[string]string{"secrules_engine": tc.engine}, "request": map[string]any{"headers": map[string]string{"Host": "example.test", "X-Lmcwhm-Block": tc.edge}}, "response": map[string]int{"http_code": tc.status}, "messages": []any{map[string]any{"message": "test", "details": map[string]string{"ruleId": tc.rule}}}}
			b, _ := json.Marshal(map[string]any{"transaction": tx})
			e, ok := ParseEvent(string(b))
			if !ok || e.Blocked != tc.blocked || e.Status != tc.status {
				t.Fatalf("event=%+v", e)
			}
		})
	}
}
