package webenv

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (e *Env) readRuntime(ctx context.Context, command string) (string, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "unix", e.adminSock())
	if err != nil {
		return "", err
	}
	defer c.Close()
	deadline := time.Now().Add(5 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	c.SetDeadline(deadline)
	if _, err = io.WriteString(c, command+"\n"); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(c, 32<<20))
	if err != nil {
		return "", err
	}
	if len(b) >= 32<<20 {
		return "", fmt.Errorf("haproxy: read-back exceeds limit")
	}
	return string(b), nil
}
func aclAddress(value string) string {
	if a, err := netip.ParseAddr(value); err == nil {
		return netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()).String()
	}
	if p, err := netip.ParsePrefix(value); err == nil {
		return p.Masked().String()
	}
	return value
}
func aclHash(entries map[string][]string) string {
	copy := map[string][]string{}
	for name, values := range entries {
		seen := map[string]bool{}
		for _, v := range values {
			seen[aclAddress(v)] = true
		}
		v := []string{}
		for s := range seen {
			v = append(v, s)
		}
		sort.Strings(v)
		copy[name] = v
	}
	b, _ := json.Marshal(copy)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// VerifyLists only reads active IP ACLs and the site-ban map. It does not reload,
// commit, or claim to verify every website rule, WAF engine or packet path.
func (e *Env) VerifyLists(ctx context.Context, x EdgeIPs, bans map[string]string) (desired, actual string, err error) {
	listsMu.Lock()
	defer listsMu.Unlock()
	want := map[string][]string{blockList: x.Block, manualList: x.Manual, allowList: x.Allow, selfList: x.Self, trustList: x.Trust, webExemptList: x.WebExempt, wafExemptList: x.WAFExempt}
	got := map[string][]string{}
	for name := range want {
		body, e2 := e.readRuntime(ctx, "show acl "+filepath.Join(e.listsDir(), name))
		if e2 != nil {
			return aclHash(want), "", e2
		}
		got[name] = []string{}
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) != 2 || !strings.HasPrefix(fields[0], "0x") {
				return aclHash(want), "", fmt.Errorf("haproxy: invalid ACL read-back for %s", name)
			}
			if _, err := netip.ParsePrefix(aclAddress(fields[1])); err != nil {
				return aclHash(want), "", fmt.Errorf("haproxy: invalid address read-back")
			}
			got[name] = append(got[name], fields[1])
		}
	}
	want["site_bans"] = []string{}
	for k, v := range bans {
		want["site_bans"] = append(want["site_bans"], k+" "+v)
	}
	body, err := e.readRuntime(ctx, "show map "+filepath.Join(e.EdgeDir(), "maps/site_bans.map"))
	if err != nil {
		return aclHash(want), "", err
	}
	got["site_bans"] = []string{}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || !strings.HasPrefix(fields[0], "0x") {
			return aclHash(want), "", fmt.Errorf("haproxy: invalid site-map read-back")
		}
		got["site_bans"] = append(got["site_bans"], fields[1]+" "+fields[2])
	}
	desired, actual = aclHash(want), aclHash(got)
	if desired != actual {
		return desired, actual, fmt.Errorf("haproxy: active IP ACL/site-map mismatch")
	}
	return desired, actual, nil
}
