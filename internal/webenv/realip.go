package webenv

// Visitor addresses behind a CDN. With Cloudflare (or another CDN) in front,
// the TCP source HAProxy sees is the CDN edge, so logs, the WAF, CrowdSec,
// rate limits and IP rules would all act on the CDN. HAProxy replaces the
// source with the address in the CDN's header, but only for connections that
// come from the CDN's own ranges (anyone else could send the header), and
// then refuses blocked visitors by that address. The block / allow lists are
// changed at runtime over the admin socket, without a reload.

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/netinfo"
)

// CDN describes the proxies whose header carries the visitor's address.
type CDN struct {
	Cloudflare []string // extra Cloudflare ranges (from the trust list)
	Ranges     []string // another CDN's ranges
	Headers    []string // visitor headers tried in order; XFF uses the trusted-chain boundary
	Tunnel     bool     // local cloudflared connections may supply CF-Connecting-IP
}

var headerRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// ValidHeader reports whether h can name the custom CDN's address header.
func ValidHeader(h string) bool { return headerRe.MatchString(h) }

func (e *Env) cdn() CDN {
	if e.CDN == nil {
		return CDN{}
	}
	return e.CDN()
}

// cdnLists renders the two range files of the CDN configuration.
func cdnLists(c CDN) (cf, custom []byte) {
	return rangeList(append(slices.Clone(netinfo.CloudflareRanges), c.Cloudflare...)), rangeList(c.Ranges)
}

func rangeList(v []string) []byte {
	seen := map[string]bool{}
	var b bytes.Buffer
	for _, s := range v {
		p, err := netip.ParsePrefix(strings.TrimSpace(s))
		if err != nil {
			a, err2 := netip.ParseAddr(strings.TrimSpace(s))
			if err2 != nil {
				continue
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if k := p.Masked().String(); !seen[k] {
			seen[k] = true
			b.WriteString(k + "\n")
		}
	}
	return b.Bytes()
}

// ---- block / allow lists ----

const (
	blockList      = "block.lst"  // automatic blocks
	manualList     = "mblock.lst" // manual blocks
	overList       = "over.lst"   // empty legacy ACL, retained for runtime upgrade compatibility
	allowList      = "allow.lst"  // manual allows
	selfList       = "self.lst"   // the server's own addresses
	trustList      = "trust.lst"
	autoExemptList = "autoban-exempt.lst"
	webExemptList  = "web-exempt.lst"
	wafExemptList  = "waf-exempt.lst"
)

// EdgeIPs are the address lists of the edge, by precedence (see
// firewall.EdgeIPs).
type EdgeIPs struct {
	Over, Allow, Self, Manual, Block, Trust []string
	AutoExempt, WebExempt, WAFExempt        []string
}

func (e *Env) listsDir() string  { return filepath.Join(e.EdgeDir(), "lists") }
func (e *Env) adminSock() string { return filepath.Join(e.EdgeDir(), "run", "admin.sock") }

// ensureLists creates empty list files so the config always loads.
func (e *Env) ensureLists() error {
	if err := os.MkdirAll(e.listsDir(), 0o755); err != nil {
		return err
	}
	for _, n := range []string{blockList, manualList, overList, allowList, selfList, trustList, autoExemptList, webExemptList, wafExemptList} {
		p := filepath.Join(e.listsDir(), n)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

var listsMu sync.Mutex

// SetLists reconciles complete runtime ACLs before persisting their contents.
func (e *Env) SetLists(ctx context.Context, x EdgeIPs) error {
	listsMu.Lock()
	defer listsMu.Unlock()
	if err := e.ensureLists(); err != nil {
		return err
	}
	var errs []string
	for _, l := range []struct {
		name string
		v    []string
	}{{blockList, x.Block}, {manualList, x.Manual}, {overList, x.Over}, {allowList, x.Allow}, {selfList, x.Self}, {trustList, x.Trust}, {autoExemptList, x.AutoExempt}, {webExemptList, x.WebExempt}, {wafExemptList, x.WAFExempt}} {
		path := filepath.Join(e.listsDir(), l.name)
		next := strings.Join(l.v, "\n")
		if len(l.v) > 0 {
			next += "\n"
		}
		// Replace the complete runtime ACL atomically, including retries after
		// partial failures or a process restart. Disk is not runtime evidence.
		if _, err := os.Stat(e.adminSock()); err == nil {
			if err := e.pushList(ctx, path, l.v); err != nil {
				errs = append(errs, err.Error())
				continue
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := writeIfChanged(path, []byte(next)); err != nil {
			return err
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("haproxy lists: %s", strings.Join(errs, "; "))
	}
	return nil
}

// pushList stages a complete ACL and commits only after every addition succeeds.
func (e *Env) pushList(ctx context.Context, path string, next []string) error {
	out, err := e.runtime(ctx, []string{"prepare acl " + path})
	if err != nil {
		return err
	}
	ver := ""
	for _, a := range out {
		if a = strings.TrimSpace(a); strings.HasPrefix(a, "New version created:") {
			ver = strings.TrimSpace(strings.TrimPrefix(a, "New version created:"))
		}
	}
	if ver == "" || strings.ContainsAny(ver, " \t") {
		return fmt.Errorf("prepare acl: %q", out)
	}
	cmds := make([]string, 0, len(next)+1)
	for _, x := range next {
		cmds = append(cmds, "add acl @"+ver+" "+path+" "+x)
	}
	if len(cmds) > 0 {
		if _, err = e.runtime(ctx, cmds); err != nil {
			return err // uncommitted version never becomes active
		}
	}
	_, err = e.runtime(ctx, []string{"commit acl @" + ver + " " + path})
	return err
}

// runtime sends commands over the admin socket in prompt mode and returns
// each answer; an answer that is not empty and not a version line is an error.
func (e *Env) runtime(ctx context.Context, cmds []string) ([]string, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "unix", e.adminSock())
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Minute))
	w := bufio.NewWriter(c)
	w.WriteString("prompt\n")
	go func() {
		for _, cmd := range cmds {
			w.WriteString(cmd + "\n")
		}
		w.WriteString("quit\n")
		w.Flush()
	}()
	// Each answer ends with an empty line followed by the "> " prompt.
	r := bufio.NewReader(c)
	var out []string
	var cur strings.Builder
	for {
		line, err := r.ReadString('\n')
		line = strings.TrimPrefix(line, "> ")
		if strings.TrimSpace(line) == "" && err == nil {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteString(line)
		if err != nil {
			break
		}
	}
	var bad []string
	for _, a := range out {
		if a = strings.TrimSpace(a); a != "" && !strings.HasPrefix(a, "New version created:") {
			bad = append(bad, a)
		}
	}
	if len(out) < len(cmds)+1 {
		return out, fmt.Errorf("haproxy: incomplete acknowledgement")
	}
	if len(bad) > 0 {
		return out, fmt.Errorf("haproxy: %s", bad[0])
	}
	return out, nil
}

// ---- User-Agent / URL lists ----

// PatternList is one edge pattern file: the values of kind (ua | url), list
// (block | allow) and match (contains | prefix | regex).
type PatternList struct {
	Kind, List, Match string
	Values            []string
}

// patternFile names the file of one list ("maps/ua_block_contains.lst").
func patternFile(kind, list, match string) string {
	return "maps/" + kind + "_" + list + "_" + match + ".lst"
}

// patternFiles renders every list file, empty ones included (the config
// always loads all of them).
func (e *Env) patternFiles(files map[string][]byte) {
	for _, k := range []string{"ua", "url"} {
		for _, l := range []string{"block", "allow"} {
			for _, m := range []string{"contains", "prefix", "regex"} {
				files[patternFile(k, l, m)] = nil
			}
		}
	}
	if e.Patterns == nil {
		return
	}
	for _, p := range e.Patterns() {
		var b bytes.Buffer
		for _, v := range p.Values {
			b.WriteString(v + "\n")
		}
		files[patternFile(p.Kind, p.List, p.Match)] = b.Bytes()
	}
}

// SetSpiderLists refreshes provider ownership without changing the config's
// stable provider ACLs. Unknown providers never cause a fake-spider verdict.
func (e *Env) SetSpiderLists(ctx context.Context, groups []SpiderGroup) error {
	listsMu.Lock()
	defer listsMu.Unlock()
	for _, g := range groups {
		if !ValidCode(g.ID) {
			continue
		}
		base := filepath.Join(e.EdgeDir(), "maps", "spider-"+g.ID)
		if err := os.MkdirAll(filepath.Dir(base), 0755); err != nil {
			return err
		}
		running := false
		if _, err := os.Stat(e.adminSock()); err == nil {
			running = true
		} else if !os.IsNotExist(err) {
			return err
		}
		// Suspend identity checks while replacing its ranges: a partial update
		// must never classify everyone as fake because its address ACL is empty.
		if running {
			if err := e.pushList(ctx, base+"-known.lst", nil); err != nil {
				return err
			}
		}
		ranges := runtimeLines(rangeList(g.Ranges))
		if running {
			if err := e.pushList(ctx, base+"-ip.lst", ranges); err != nil {
				return err
			}
		}
		if err := writeIfChanged(base+"-ip.lst", rangeList(g.Ranges)); err != nil {
			return err
		}
		var known []string
		if len(ranges) > 0 {
			known = []string{"0.0.0.0/0", "::/0"}
		}
		if running {
			if err := e.pushList(ctx, base+"-known.lst", known); err != nil {
				return err
			}
		}
		if err := writeIfChanged(base+"-known.lst", rangeList(known)); err != nil {
			return err
		}
	}
	return nil
}

// SetSiteBans reconciles the complete site+IP map; it never changes kernel rules.
func (e *Env) SetSiteBans(ctx context.Context, entries map[string]string) error {
	listsMu.Lock()
	defer listsMu.Unlock()
	path := filepath.Join(e.EdgeDir(), "maps", "site_bans.map")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	body := siteBanBody(entries)
	if _, err := os.Stat(e.adminSock()); err == nil {
		if err := e.pushMapSnapshot(ctx, path, entries); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeIfChanged(path, body)
}
func siteBanBody(entries map[string]string) []byte {
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		if runtimeValueSafe(k) && runtimeValueSafe(entries[k]) {
			b.WriteString(k + " " + entries[k] + "\n")
		}
	}
	return []byte(b.String())
}
func (e *Env) pushMapSnapshot(ctx context.Context, path string, entries map[string]string) error {
	out, err := e.runtime(ctx, []string{"prepare map " + path})
	if err != nil {
		return err
	}
	ver := ""
	for _, s := range out {
		if strings.HasPrefix(strings.TrimSpace(s), "New version created:") {
			ver = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "New version created:"))
		}
	}
	if ver == "" || strings.ContainsAny(ver, " \t\r\n") {
		return fmt.Errorf("haproxy: missing map version")
	}
	cmds := []string{}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	// map_end uses the first matching suffix; narrower wildcard hosts go first.
	slices.SortFunc(keys, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys {
		v := entries[k]
		if !runtimeValueSafe(k) || !runtimeValueSafe(v) {
			return fmt.Errorf("haproxy: invalid map value")
		}
		cmds = append(cmds, "add map @"+ver+" "+path+" "+k+" "+v)
	}
	if len(cmds) > 0 {
		if _, err := e.runtime(ctx, cmds); err != nil {
			return err
		}
	}
	_, err = e.runtime(ctx, []string{"commit map @" + ver + " " + path})
	return err
}

func (e *Env) RuntimeAvailable() bool { _, err := os.Stat(e.adminSock()); return err == nil }
