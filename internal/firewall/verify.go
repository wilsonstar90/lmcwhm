package firewall

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// LayerCheck describes read-back evidence, independently of last apply status.
// A runtime hash is not proof of packet routing through that runtime.
type LayerCheck struct {
	State    string `json:"state"`
	Desired  string `json:"desired_hash,omitempty"`
	Actual   string `json:"actual_hash,omitempty"`
	At       int64  `json:"checked_at"`
	Coverage string `json:"coverage"`
	Error    string `json:"error,omitempty"`
}

func (sv *Service) RecordCheck(layer string, check LayerCheck) {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	if sv.checks == nil {
		sv.checks = map[string]LayerCheck{}
	}
	sv.checks[layer] = check
}
func (sv *Service) Checks() map[string]LayerCheck {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	out := map[string]LayerCheck{}
	for _, layer := range []string{"kernel", "edge"} {
		x, ok := sv.checks[layer]
		if !ok {
			x.State = "unknown"
		}
		out[layer] = x
	}
	return out
}
func kernelHash(body []byte) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", err
	}
	entries, ok := doc["nftables"].([]any)
	if !ok {
		return "", errors.New("nftables: invalid read-back")
	}
	var clean func(any) any
	clean = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, v := range x {
				switch k {
				case "handle", "packets", "bytes", "expires":
					continue
				}
				out[k] = clean(v)
			}
			return out
		case []any:
			out := []any{}
			for _, v := range x {
				out = append(out, clean(v))
			}
			return out
		default:
			return v
		}
	}
	normalized := []any{}
	for _, entry := range entries {
		m, ok := entry.(map[string]any)
		if !ok {
			return "", errors.New("nftables: invalid item")
		}
		if _, meta := m["metainfo"]; meta {
			continue
		}
		if set, ok := m["set"].(map[string]any); ok {
			// Timeout memberships expire in the kernel autonomously. This diagnostic
			// checks static rules/sets only; it never claims to verify timed members.
			name, _ := set["name"].(string)
			if name == "ban4" || name == "ban6" || name == "mban4" || name == "mban6" {
				delete(set, "elem")
			}
		}
		normalized = append(normalized, clean(m))
	}
	if len(normalized) == 0 {
		return "", errors.New("nftables: empty read-back")
	}
	b, _ := json.Marshal(normalized)
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
func (sv *Service) readKernelHash(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sv.nft, "-j", "list", "table", "inet", Table).Output()
	if err != nil {
		return "", fmt.Errorf("nftables: read-back unavailable: %w", err)
	}
	return kernelHash(out)
}

// captureKernel runs only after a successful write, while applyMu is held.
func (sv *Service) captureKernel(ctx context.Context, c Config) {
	sv.kernelBaseline = ""
	if !c.Enabled {
		return
	}
	hash, err := sv.readKernelHash(ctx)
	if err == nil {
		sv.kernelBaseline = hash
	}
}
func (sv *Service) VerifyKernel(ctx context.Context) LayerCheck {
	sv.applyMu.Lock()
	defer sv.applyMu.Unlock()
	check := LayerCheck{State: "unknown", At: time.Now().Unix(), Coverage: "runtime rules and static sets since last successful apply; timeout memberships and packet path excluded"}
	defer func() { sv.RecordCheck("kernel", check) }()
	c, err := sv.Config(ctx)
	if err != nil {
		check.Error = err.Error()
		return check
	}
	if !c.Enabled || !sv.Available() {
		check.State = "inactive"
		return check
	}
	check.Desired = sv.kernelBaseline
	check.Actual, err = sv.readKernelHash(ctx)
	if err != nil {
		check.Error = err.Error()
		return check
	}
	if check.Desired == "" {
		check.Error = "nftables: no verified baseline from last apply"
		return check
	}
	check.State = "applied"
	if !strings.EqualFold(check.Desired, check.Actual) {
		check.State = "error"
		check.Error = "nftables: runtime differs from last successful apply"
	}
	return check
}
