// Package firewall manages the server firewall as one nftables table
// ("inet lmcwhm") that is regenerated from the database and replaced
// atomically. Other tables (ufw, Docker) are never touched. IP blocks can
// also be pushed to Cloudflare (edge) and a Linode Cloud Firewall (network).
package firewall

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/secrets"
	"github.com/wilsonstar90/lmcwhm/internal/store"
)

var (
	ErrNoNft      = errors.New("fw.no_nft")
	ErrBadRule    = errors.New("fw.invalid_rule")
	ErrBadIP      = errors.New("fw.invalid_ip")
	ErrBadPolicy  = errors.New("fw.invalid_policy")
	ErrNotFound   = errors.New("fw.not_found")
	ErrSelf       = errors.New("fw.self_block") // the panel user's own address
	ErrNoPending  = errors.New("fw.nothing_to_confirm")
	ErrNftRejects = errors.New("fw.ruleset_rejected")
)

const (
	Table       = "lmcwhm"
	settingsKey = "firewall"
)

// ConfirmWindow is how long a "drop" policy waits for the browser to confirm
// it can still reach the panel before reverting to "accept".
var ConfirmWindow = 60 * time.Second

// Config is stored as JSON in the settings table; tokens are sealed.
type Config struct {
	Enabled bool   `json:"enabled"`
	Policy  string `json:"policy"` // accept | drop (default for new inbound connections)
	Ping    bool   `json:"ping"`   // answer ICMP echo
	// Protect is the old "always accept SSH, panel and web" switch; it only
	// decides whether the system rules that replaced it start enabled.
	Protect bool `json:"protect,omitempty"`

	LinodeToken    string `json:"linode_token,omitempty"` // sealed at rest
	LinodeFirewall int    `json:"linode_firewall"`
	LinodeSync     bool   `json:"linode_sync"`  // push the block list
	LinodePorts    bool   `json:"linode_ports"` // keep an ACCEPT rule for protected ports
	CFSync         bool   `json:"cf_sync"`      // push the block list to every Cloudflare zone
	// Unconfirmed is set while a "drop" policy waits for confirmation, so a
	// panel restart in that window reverts instead of keeping it.
	Unconfirmed bool `json:"unconfirmed,omitempty"`
}

func defaults() Config { return Config{Policy: "accept", Ping: true, Protect: true} }

type Rule struct {
	ID        int64  `json:"id"`
	Action    string `json:"action"`
	Proto     string `json:"proto"`
	Ports     string `json:"ports"`
	Source    string `json:"source"`
	Remark    string `json:"remark"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"created_at"`
	// System marks the rules the panel creates for itself (ssh | panel | web).
	// Their ports follow sshd and the panel settings.
	System string `json:"system,omitempty"`
}

type IP struct {
	Scope     string `json:"scope,omitempty"`
	Site      string `json:"site,omitempty"`
	ID        int64  `json:"id"`
	IP        string `json:"ip"`
	List      string `json:"list"` // block | allow
	Source    string `json:"source"`
	Remark    string `json:"remark"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedAt int64  `json:"created_at"`
	// Overridden: an automatic block the allow list or the server's own
	// addresses override (kept, never applied).
	Overridden bool `json:"overridden,omitempty"`
}

type Service struct {
	st  *store.Store
	box *secrets.Box
	// PanelPort returns the current panel port (protected under "drop").
	PanelPort func() int
	// OnBlocksChanged is called (debounced) after an active manual block or
	// allow entry changes (what is synced to Linode / Cloudflare).
	OnBlocksChanged func()
	// OnListsChanged is called (debounced) after any block / allow / trust
	// entry or the enabled switch changes: the edge proxy blocks by the
	// visitor's real address too (behind a CDN the TCP source is the CDN).
	OnListsChanged func()
	// OnWAFBlock reports a newly recorded WAF-triggered block not already covered by
	// an active block entry. Called after the write/apply succeeds, outside locks.
	OnWAFBlock func(context.Context, IP)
	// Self overrides the server's own addresses (tests); nil reads the interfaces.
	Self func() []netip.Prefix
	// Guarded lists the database ports published for remote access: only
	// sources the accept rules name reach them (see guard.go).
	Guarded func(ctx context.Context) []int
	nft     string // nft binary ("" = not installed)

	stateMu        sync.Mutex
	states         map[string]ApplyState
	checks         map[string]LayerCheck
	kernelBaseline string // protected by applyMu
	applyMu        sync.Mutex
	needsApply     atomic.Bool
	remoteMu       sync.Mutex
	mu             sync.Mutex
	revert         *time.Timer
	pending        bool
	armedAt        time.Time
	syncT          *time.Timer
	listT          *time.Timer
	logf           func(string, ...any)
	seeded         atomic.Bool
}

func New(st *store.Store, box *secrets.Box, logf func(string, ...any)) *Service {
	nft, _ := exec.LookPath("nft")
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Service{st: st, box: box, nft: nft, logf: logf, PanelPort: func() int { return 0 }}
}

func (sv *Service) Available() bool { return sv.nft != "" }

// ---- config ----

func (sv *Service) Config(ctx context.Context) (Config, error) {
	c := defaults()
	var raw string
	err := sv.st.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return c, err
	}
	if c.LinodeToken != "" {
		if c.LinodeToken, err = sv.box.Open(c.LinodeToken); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (sv *Service) saveConfig(ctx context.Context, c Config) error {
	if c.Policy != "accept" && c.Policy != "drop" {
		return ErrBadPolicy
	}
	if c.LinodeToken != "" {
		c.LinodeToken = sv.box.Seal(c.LinodeToken)
	}
	b, _ := json.Marshal(c)
	_, err := sv.st.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, string(b))
	return err
}

// Update changes the configuration and applies it. Switching to (or staying
// on) the "drop" policy arms the revert timer; see Confirm.
func (sv *Service) Update(ctx context.Context, fn func(*Config)) (Config, bool, error) {
	c, err := sv.Config(ctx)
	if err != nil {
		return c, false, err
	}
	fn(&c)
	if err := sv.saveConfig(ctx, c); err != nil {
		return c, false, err
	}
	armed, err := sv.applyGuarded(ctx, c)
	return c, armed, err
}

// SaveCloud changes only the Cloudflare / Linode settings: the local ruleset
// is not reinstalled, so no confirmation is needed.
func (sv *Service) SaveCloud(ctx context.Context, fn func(*Config)) error {
	c, err := sv.Config(ctx)
	if err != nil {
		return err
	}
	local := [3]any{c.Enabled, c.Policy, c.Ping}
	fn(&c)
	if local != [3]any{c.Enabled, c.Policy, c.Ping} {
		return ErrBadPolicy
	}
	return sv.saveConfig(ctx, c)
}

// ---- validation ----

var portsRe = regexp.MustCompile(`^\d{1,5}(-\d{1,5})?(,\d{1,5}(-\d{1,5})?){0,29}$`)

func validPorts(p string) bool {
	if !portsRe.MatchString(p) {
		return false
	}
	for _, part := range strings.Split(p, ",") {
		a, b, isRange := strings.Cut(part, "-")
		x, _ := strconv.Atoi(a)
		y := x
		if isRange {
			y, _ = strconv.Atoi(b)
		}
		if x < 1 || y > 65535 || y < x {
			return false
		}
	}
	return true
}

// NormIP returns the canonical form of an address or CIDR ("1.2.3.4",
// "10.0.0.0/8", "2001:db8::/32"); a /32 or /128 becomes a plain address.
func NormIP(s string) (netip.Prefix, string, error) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), a.String(), nil
	}
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return p, "", ErrBadIP
	}
	if p.Addr().Is4In6() {
		if p.Bits() < 96 {
			return p, "", ErrBadIP
		}
		p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
	}
	p = p.Masked()
	if p.IsSingleIP() {
		return p, p.Addr().String(), nil
	}
	if p.Bits() == 0 {
		return p, "", ErrBadIP // never block or allow the whole Internet
	}
	return p, p.String(), nil
}

// maxRuleSources is how many addresses one port rule may name.
const maxRuleSources = 50

// sourceMatches are the nft matches of the rule's sources, one per address
// family ([""] = from anywhere).
func (r Rule) sourceMatches() []string {
	if r.Source == "" {
		return []string{""}
	}
	var v4, v6 []string
	for _, s := range strings.Split(r.Source, ",") {
		if p, _, err := NormIP(s); err == nil && p.Addr().Is6() {
			v6 = append(v6, s)
		} else if err == nil {
			v4 = append(v4, s)
		}
	}
	var out []string
	for _, f := range []struct {
		kw   string
		list []string
	}{{"ip", v4}, {"ip6", v6}} {
		switch {
		case len(f.list) == 1:
			out = append(out, f.kw+" saddr "+f.list[0]+" ")
		case len(f.list) > 1:
			out = append(out, f.kw+" saddr { "+strings.Join(f.list, ", ")+" } ")
		}
	}
	return out
}

func (r *Rule) validate() error {
	r.Ports, r.Source = strings.ReplaceAll(strings.TrimSpace(r.Ports), " ", ""), strings.TrimSpace(r.Source)
	if r.Action != "accept" && r.Action != "drop" || r.Proto != "tcp" && r.Proto != "udp" && r.Proto != "both" || !validPorts(r.Ports) {
		return ErrBadRule
	}
	if r.Source != "" {
		// Several sources: one per line (or comma separated), stored with commas.
		var out []string
		seen := map[string]bool{}
		for _, f := range strings.FieldsFunc(r.Source, func(c rune) bool { return c == ',' || c == '\n' || c == '\r' || c == ' ' || c == '\t' }) {
			_, norm, err := NormIP(f)
			if err != nil {
				return ErrBadRule
			}
			if !seen[norm] {
				seen[norm] = true
				out = append(out, norm)
			}
		}
		if len(out) > maxRuleSources {
			return ErrBadRule
		}
		r.Source = strings.Join(out, ",")
	}
	if len(r.Remark) > 200 {
		r.Remark = r.Remark[:200]
	}
	return nil
}

// ---- rules ----

func (sv *Service) Rules(ctx context.Context) ([]Rule, error) {
	if err := sv.seedSystem(ctx); err != nil {
		return nil, err
	}
	// System rules come first, so a user drop rule cannot lock SSH out.
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id, action, proto, ports, source, remark, enabled, created_at, system FROM fw_rules ORDER BY system = '', id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var r Rule
		if err := rows.Scan(&r.ID, &r.Action, &r.Proto, &r.Ports, &r.Source, &r.Remark, &r.Enabled, &r.CreatedAt, &r.System); err != nil {
			return nil, err
		}
		if p := sv.systemPorts(r.System); p != "" {
			r.Ports = p
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const seededKey = "fw_system_seeded"

// seedSystem creates the system rules once (they replace the old Protect
// switch and start enabled when it was on). Deleted ones are not recreated.
func (sv *Service) seedSystem(ctx context.Context) error {
	if sv.seeded.Load() {
		return nil
	}
	var x string
	if sv.st.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, seededKey).Scan(&x) == nil {
		sv.seeded.Store(true)
		return nil
	}
	c, err := sv.Config(ctx)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, sys := range []string{"ssh", "panel", "web"} {
		ports := sv.systemPorts(sys)
		if ports == "" {
			continue
		}
		if _, err := sv.st.DB.ExecContext(ctx, `INSERT INTO fw_rules(action, proto, ports, source, remark, enabled, created_at, system) VALUES('accept','tcp',?,'','',?,?,?)`,
			ports, c.Protect, now, sys); err != nil {
			return err
		}
	}
	if _, err := sv.st.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, '1') ON CONFLICT(key) DO NOTHING`, seededKey); err != nil {
		return err
	}
	sv.seeded.Store(true)
	return nil
}

// systemPorts are the live ports of a system rule ("" for user rules).
func (sv *Service) systemPorts(sys string) string {
	switch sys {
	case "ssh":
		return strings.ReplaceAll(joinInts(SSHPorts()), " ", "")
	case "panel":
		if p := sv.PanelPort(); p > 0 {
			return strconv.Itoa(p)
		}
	case "web":
		return "80,443"
	}
	return ""
}

// SaveRule creates (ID 0) or replaces a rule and applies the ruleset.
func (sv *Service) SaveRule(ctx context.Context, r Rule) (Rule, bool, error) {
	if err := r.validate(); err != nil {
		return r, false, err
	}
	if r.ID == 0 {
		r.System = ""
		r.CreatedAt = time.Now().Unix()
		res, err := sv.st.DB.ExecContext(ctx, `INSERT INTO fw_rules(action, proto, ports, source, remark, enabled, created_at) VALUES(?,?,?,?,?,?,?)`,
			r.Action, r.Proto, r.Ports, r.Source, r.Remark, r.Enabled, r.CreatedAt)
		if err != nil {
			return r, false, err
		}
		r.ID, _ = res.LastInsertId()
	} else {
		// A system rule keeps its kind; its ports follow the services.
		var sys string
		if err := sv.st.DB.QueryRowContext(ctx, `SELECT system FROM fw_rules WHERE id = ?`, r.ID).Scan(&sys); errors.Is(err, sql.ErrNoRows) {
			return r, false, ErrNotFound
		} else if err != nil {
			return r, false, err
		}
		if r.System = sys; sys != "" {
			r.Ports = sv.systemPorts(sys)
		}
		res, err := sv.st.DB.ExecContext(ctx, `UPDATE fw_rules SET action=?, proto=?, ports=?, source=?, remark=?, enabled=? WHERE id=?`,
			r.Action, r.Proto, r.Ports, r.Source, r.Remark, r.Enabled, r.ID)
		if err != nil {
			return r, false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return r, false, ErrNotFound
		}
	}
	armed, err := sv.Apply(ctx)
	return r, armed, err
}

func (sv *Service) DeleteRule(ctx context.Context, id int64) (bool, error) {
	res, err := sv.st.DB.ExecContext(ctx, `DELETE FROM fw_rules WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, ErrNotFound
	}
	return sv.Apply(ctx)
}

// ---- IP lists ----

func (sv *Service) IPs(ctx context.Context, list string) ([]IP, error) {
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id, ip, list, source, remark, expires_at, created_at FROM fw_ips
		WHERE (? = '' OR list = ?) AND (expires_at = 0 OR expires_at > ?) ORDER BY id DESC`, list, list, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IP{}
	for rows.Next() {
		var x IP
		if err := rows.Scan(&x.ID, &x.IP, &x.List, &x.Source, &x.Remark, &x.ExpiresAt, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// AddIP blocks or allows an address / CIDR; ttl 0 is permanent. A temporary
// block is also pushed into the live ruleset without a full reload.
func (sv *Service) AddIP(ctx context.Context, ip, list string, ttl time.Duration, source, remark string) (IP, error) {
	return sv.addIP(ctx, ip, list, ttl, source, remark, false)
}

// AddWAFBan records a WAF-triggered automatic ban. Source metadata comes from
// the security-event service, never from parsing a human-readable remark.
func (sv *Service) AddWAFBan(ctx context.Context, ip string, ttl time.Duration, remark string) (IP, error) {
	return sv.addIP(ctx, ip, "block", ttl, "autoban", remark, true)
}

func (sv *Service) addIP(ctx context.Context, ip, list string, ttl time.Duration, source, remark string, waf bool) (IP, error) {
	pfx, norm, err := NormIP(ip)
	if err != nil {
		return IP{}, err
	}
	if list != "block" && list != "allow" {
		return IP{}, ErrBadIP
	}
	if source == "manual" {
		if err := sv.checkManual(ctx, pfx, norm, list); err != nil {
			return IP{}, err
		}
	} else if list == "block" && sv.Allowed(ctx, norm) {
		return IP{}, ErrAllowed // the allow list and the server's own addresses win
	}
	x := IP{IP: norm, List: list, Source: source, Remark: remark, CreatedAt: time.Now().Unix()}
	if ttl > 0 {
		x.ExpiresAt = time.Now().Add(ttl).Unix()
	}
	tx, err := sv.st.DB.BeginTx(ctx, nil)
	if err != nil {
		return x, err
	}
	defer tx.Rollback()
	if source == "autoban" {
		covered, err := coveringBlock(ctx, tx, pfx)
		if err != nil {
			return IP{}, err
		}
		if covered {
			return IP{}, ErrAlreadyBlocked
		}
	}
	novel := sv.newWAFBlock(ctx, tx, pfx, waf)
	err = tx.QueryRowContext(ctx, `INSERT INTO fw_ips(ip, list, source, remark, expires_at, created_at) VALUES(?,?,?,?,?,?)
 ON CONFLICT(ip, list, source) DO UPDATE SET remark=excluded.remark, expires_at=excluded.expires_at
 RETURNING id`, x.IP, x.List, x.Source, x.Remark, x.ExpiresAt, x.CreatedAt).Scan(&x.ID)
	if err != nil {
		return x, err
	}
	if err := tx.Commit(); err != nil {
		return x, err
	}
	sv.listsChanged()
	if source == "manual" {
		sv.blocksChanged()
	}
	c, _ := sv.Config(ctx)
	if c.Enabled && sv.Available() {
		if source == "autoban" && ttl > 0 && pfx.IsSingleIP() {
			// A novel automatic address has no competing membership or timeout.
			// Keep the small update fast; errors retain desired state for full retry.
			set := "ban4"
			if pfx.Addr().Is6() {
				set = "ban6"
			}
			sv.applyMu.Lock()
			rev := sv.MarkPending("kernel")
			err := sv.run(ctx, fmt.Sprintf("add element inet %s %s { %s timeout %ds }\n", Table, set, norm, int(ttl.Seconds())+1))
			if err != nil {
				sv.needsApply.Store(true)
			}
			sv.RecordApply("kernel", rev, true, err)
			sv.applyMu.Unlock()
			if err != nil {
				return x, err
			}
		} else if source == "manual" {
			if _, err := sv.Apply(ctx); err != nil {
				return x, err
			}
		} else if err := sv.applyBans(ctx); err != nil {
			return x, err
		}
	}
	if novel {
		sv.OnWAFBlock(ctx, x)
	}
	return x, nil
}

func (sv *Service) DeleteIP(ctx context.Context, id int64) error {
	x := IP{ID: id}
	err := sv.st.DB.QueryRowContext(ctx, `SELECT ip, list, source, expires_at FROM fw_ips WHERE id = ?`, id).Scan(&x.IP, &x.List, &x.Source, &x.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return sv.removeIP(ctx, x)
}

// RemoveIP removes every membership for an exact address/list (explicit unban).
// Background sources must use SyncBans, which removes only their memberships.
func (sv *Service) RemoveIP(ctx context.Context, ip, list string) error {
	_, norm, err := NormIP(ip)
	if err != nil {
		return err
	}
	var x IP
	if sv.st.DB.QueryRowContext(ctx, `SELECT ip, list, source, expires_at FROM fw_ips WHERE ip = ? AND list = ? ORDER BY (source = 'manual') DESC`, norm, list).Scan(&x.IP, &x.List, &x.Source, &x.ExpiresAt) != nil {
		return nil
	}
	return sv.removeIP(ctx, x)
}

func (sv *Service) removeIP(ctx context.Context, x IP) error {
	query, args := `DELETE FROM fw_ips WHERE ip = ? AND list = ?`, []any{x.IP, x.List}
	if x.ID != 0 {
		query, args = `DELETE FROM fw_ips WHERE id = ?`, []any{x.ID}
	}
	if _, err := sv.st.DB.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	sv.listsChanged()
	if x.Source == "manual" {
		sv.blocksChanged()
	}
	if x.List == "block" {
		// Lifting a block cannot cut anyone off: no confirmation needed.
		if err := sv.applyBans(ctx); err != nil {
			return err
		}
	} else if c, _ := sv.Config(ctx); c.Enabled && sv.Available() {
		if _, err := sv.Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

// ManualIPs lists the active entries of list ("block" or "allow") added
// by hand in the panel or MCP: these are synced to enabled cloud providers.
// Automatic feed/CrowdSec memberships remain local.
func (sv *Service) ManualIPs(ctx context.Context, list string) ([]string, error) {
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT ip FROM fw_ips WHERE list = ? AND source = 'manual' AND (expires_at = 0 OR expires_at > ?) ORDER BY id`, list, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var ip string
		rows.Scan(&ip)
		out = append(out, ip)
	}
	return out, rows.Err()
}

func (sv *Service) blocksChanged() {
	sv.MarkPending("cloud")
	if sv.OnBlocksChanged == nil {
		return
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.syncT != nil {
		sv.syncT.Stop()
	}
	sv.syncT = time.AfterFunc(5*time.Second, sv.OnBlocksChanged)
}

func (sv *Service) listsChanged() {
	sv.MarkPending("edge")
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.OnListsChanged == nil {
		return
	}
	if sv.listT != nil {
		sv.listT.Stop()
	}
	sv.listT = time.AfterFunc(2*time.Second, sv.OnListsChanged)
}

// EdgeIPs match resolved visitors independently of the kernel enable switch.
// Manual allows precede manual blocks, then system/trusted automatic exemptions.
// Over remains an empty legacy render field for upgrade compatibility.
type EdgeIPs struct {
	Over, Allow, Self, Manual, Block, Trust []string
	AutoExempt, WebExempt, WAFExempt        []string
}

func (sv *Service) EdgeLists(ctx context.Context) (EdgeIPs, error) {
	e := EdgeIPs{Over: []string{}, Allow: []string{}, Self: []string{}, Manual: []string{}, Block: []string{}, Trust: []string{}}
	ips, err := sv.IPs(ctx, "")
	if err != nil {
		return e, err
	}
	norm := func(xs []IP) []string {
		out := []string{}
		for _, x := range effectiveMemberships(xs) {
			if _, n, err := NormIP(x.IP); err == nil {
				out = append(out, n)
			}
		}
		sort.Strings(out)
		return out
	}
	var trust []IP
	for _, x := range ips {
		if x.List == "trust" {
			trust = append(trust, x)
		}
	}
	e.Trust = norm(trust)
	exemptions, err := sv.Exemptions(ctx)
	if err != nil {
		return e, err
	}
	for _, x := range exemptions {
		switch x.Scope {
		case "autoban":
			e.AutoExempt = append(e.AutoExempt, x.IP)
		case "web":
			e.WebExempt = append(e.WebExempt, x.IP)
		case "waf":
			e.WAFExempt = append(e.WAFExempt, x.IP)
		}
	}
	for _, x := range ips {
		if x.List == "allow" && x.Source == "manual" {
			e.AutoExempt = append(e.AutoExempt, x.IP)
			e.WebExempt = append(e.WebExempt, x.IP)
			e.WAFExempt = append(e.WAFExempt, x.IP)
		}
	}
	cls := sv.classify(ips)
	e.Over, e.Manual, e.Block = norm(cls.over), norm(cls.mblock), norm(cls.block)
	e.Allow = norm(cls.allow)
	// The server's own addresses skip IP blocks, IDC and CC only (the WAF and
	// the UA / URL lists still check them). Loopback is left out: the edge
	// sees it only for local tools and tests, never for a visitor.
	for _, p := range cls.self {
		if !p.Addr().IsLoopback() {
			e.Self = append(e.Self, p.String())
		}
	}
	sort.Strings(e.Self)
	return e, nil
}

// ---- ruleset ----

// SSHPorts reads the ports sshd listens on (default 22).
func SSHPorts() []int {
	files := []string{"/etc/ssh/sshd_config"}
	extra, _ := filepath.Glob("/etc/ssh/sshd_config.d/*.conf")
	files = append(files, extra...)
	seen := map[int]bool{}
	var out []int
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) == 2 && strings.EqualFold(fields[0], "Port") {
				if p, err := strconv.Atoi(fields[1]); err == nil && !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
		fh.Close()
	}
	if len(out) == 0 {
		out = []int{22}
	}
	return out
}

// ProtectedPorts are the TCP ports of the enabled system accept rules (what
// the Linode Cloud Firewall keeps open).
func (sv *Service) ProtectedPorts(ctx context.Context) []int {
	rules, err := sv.Rules(ctx)
	if err != nil {
		return nil
	}
	set := map[int]bool{}
	for _, r := range rules {
		if r.System == "" || !r.Enabled || r.Action != "accept" || r.Source != "" || r.Proto == "udp" {
			continue
		}
		for _, part := range strings.Split(r.Ports, ",") {
			if p, err := strconv.Atoi(part); err == nil {
				set[p] = true
			}
		}
	}
	out := make([]int, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, ", ")
}

func elems(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return " elements = { " + strings.Join(v, ", ") + " };"
}

// Ruleset renders the table definition.
func (sv *Service) Ruleset(ctx context.Context, c Config) (string, error) {
	rules, err := sv.Rules(ctx)
	if err != nil {
		return "", err
	}
	ips, err := sv.IPs(ctx, "")
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	sets := map[string][]string{}
	fam := func(p netip.Prefix) string {
		if p.Addr().Is6() {
			return "6"
		}
		return "4"
	}
	add := func(base string, xs []IP, timed bool) {
		for _, x := range effectiveMemberships(xs) {
			p, norm, err := NormIP(x.IP)
			if err != nil {
				continue
			}
			if timed && x.ExpiresAt > 0 && p.IsSingleIP() {
				sets[strings.TrimSuffix(base, "block")+"ban"+fam(p)] = append(sets[strings.TrimSuffix(base, "block")+"ban"+fam(p)], fmt.Sprintf("%s timeout %ds", norm, x.ExpiresAt-now+1))
				continue
			}
			sets[base+fam(p)] = append(sets[base+fam(p)], norm)
		}
	}
	cls := sv.classify(ips)
	add("allow", cls.allow, false)
	for _, p := range cls.self {
		sets["self"+fam(p)] = append(sets["self"+fam(p)], p.String())
	}
	add("over", cls.over, false)
	add("mblock", cls.mblock, true) // timed single addresses: mban
	add("block", cls.block, true)   // timed single addresses: ban
	var trust []IP
	for _, x := range ips {
		if x.List == "trust" {
			trust = append(trust, x)
		}
	}
	add("trust", trust, false)
	var b strings.Builder
	fmt.Fprintf(&b, "# Generated by lmcwhm from its database — edit in the panel.\ntable inet %s {\n", Table)
	for _, s := range []struct{ name, typ, flags string }{
		{"allow4", "ipv4_addr", "interval; auto-merge;"}, {"allow6", "ipv6_addr", "interval; auto-merge;"},
		{"over4", "ipv4_addr", "interval; auto-merge;"}, {"over6", "ipv6_addr", "interval; auto-merge;"},
		{"mblock4", "ipv4_addr", "interval; auto-merge;"}, {"mblock6", "ipv6_addr", "interval; auto-merge;"},
		{"mban4", "ipv4_addr", "timeout;"}, {"mban6", "ipv6_addr", "timeout;"},
		{"self4", "ipv4_addr", "interval; auto-merge;"}, {"self6", "ipv6_addr", "interval; auto-merge;"},
		{"block4", "ipv4_addr", "interval; auto-merge;"}, {"block6", "ipv6_addr", "interval; auto-merge;"},
		{"ban4", "ipv4_addr", "timeout;"}, {"ban6", "ipv6_addr", "timeout;"},
		{"trust4", "ipv4_addr", "interval; auto-merge;"}, {"trust6", "ipv6_addr", "interval; auto-merge;"},
	} {
		fmt.Fprintf(&b, "\tset %s { type %s; flags %s%s }\n", s.name, s.typ, s.flags, elems(sets[s.name]))
	}
	// Manual IP allows precede every IP-list drop.
	var drops strings.Builder
	for _, x := range []struct{ fam, set string }{{"ip", "mblock4"}, {"ip6", "mblock6"}, {"ip", "mban4"}, {"ip6", "mban6"}} {
		match := fmt.Sprintf("%s saddr @%s", x.fam, x.set)
		fmt.Fprintf(&drops, "\t\t%s %s\n\t\t%s counter drop\n", match, logDrop(strings.TrimPrefix(strings.TrimRight(x.set, "46"), "m")), match)
	}

	// Trusted ranges (Cloudflare, crawlers) are never banned automatically,
	// but get no other exemption: port rules and the default policy still apply.
	// Every drop is logged first (rate limited: a limit that fails only skips
	// the log, never the drop), for the firewall log: TCP, UDP and ICMP alike.
	for _, x := range []struct{ fam, set string }{{"ip", "block4"}, {"ip6", "block6"}, {"ip", "ban4"}, {"ip6", "ban6"}} {
		// Neither trusted ranges nor the server's own addresses (container
		// bridges) are banned automatically; a manual block above still holds.
		n := x.set[len(x.set)-1:]
		match := fmt.Sprintf("%s saddr @%s %s saddr != @trust%s %s saddr != @self%s", x.fam, x.set, x.fam, n, x.fam, n)
		fmt.Fprintf(&drops, "\t\t%s %s\n\t\t%s counter drop\n", match, logDrop(strings.TrimRight(x.set, "46")), match)
	}
	fmt.Fprintf(&b, "\tchain input {\n\t\ttype filter hook input priority -10; policy %s;\n", c.Policy)
	b.WriteString("\t\tiif \"lo\" accept\n")

	b.WriteString("\t\tip saddr @allow4 accept\n\t\tip6 saddr @allow6 accept\n")
	b.WriteString(httpAwareDrops(drops.String(), "tcp dport", sv.HTTPPorts()))
	// Port forwards (their own table) were checked there: let them through.
	b.WriteString("\t\tct status dnat accept\n")
	b.WriteString("\t\tct state established,related accept\n\t\tct state invalid drop\n")
	if !c.Ping {
		b.WriteString("\t\ticmp type echo-request drop\n\t\ticmpv6 type echo-request drop\n")
	}
	// ICMPv6 carries neighbour discovery: dropping it breaks IPv6 entirely.
	b.WriteString("\t\tmeta l4proto { icmp, ipv6-icmp } accept\n")
	if c.Policy == "drop" {
		// Containers reach host services (DNS, published ports) over the bridges.
		b.WriteString("\t\tiifname \"docker0\" accept\n\t\tiifname \"br-*\" accept\n")
	}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		ports := strings.ReplaceAll(r.Ports, ",", ", ")
		protos := []string{r.Proto}
		if r.Proto == "both" {
			protos = []string{"tcp", "udp"}
		}
		comment := "rule " + strconv.FormatInt(r.ID, 10)
		if r.System != "" {
			comment = "system " + r.System
		}
		for _, src := range r.sourceMatches() {
			for _, p := range protos {
				if r.Action == "drop" {
					fmt.Fprintf(&b, "\t\t%s%s dport { %s } %s\n", src, p, ports, logDrop("rule"+strconv.FormatInt(r.ID, 10)))
				}
				fmt.Fprintf(&b, "\t\t%s%s dport { %s } %s comment \"%s\"\n", src, p, ports, r.Action, comment)
			}
		}
	}
	guardIn, guardFw := guardRules(rules, sv.guarded(ctx))
	b.WriteString(guardIn)
	if c.Policy == "drop" {
		b.WriteString("\t\tct state new " + logDrop("policy") + "\n")
	}
	b.WriteString("\t}\n")
	// Docker-published ports are forwarded, not delivered to input.
	b.WriteString("\tchain forward {\n\t\ttype filter hook forward priority -10; policy accept;\n")

	b.WriteString("\t\tip saddr @allow4 accept\n\t\tip6 saddr @allow6 accept\n")
	// Managed HTTP entrypoints use host networking. Forwarded services do not
	// inherit a UA bypass merely because their published port is 80 or 443.
	b.WriteString(drops.String())
	b.WriteString("\t\tct state established,related accept\n\t\tct state invalid drop\n")
	// Only externally initiated Docker DNAT connections enter published.
	// Container egress, bridge traffic and unrelated routing remain untouched.
	for _, bridge := range []string{"docker0", "br-*"} {
		fmt.Fprintf(&b, "\t\tiifname != \"docker0\" iifname != \"br-*\" oifname \"%s\" ct status dnat jump published\n", bridge)
	}
	b.WriteString(guardFw)
	b.WriteString("\t\tct status dnat accept\n")
	b.WriteString("\t}\n\tchain published {\n")
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		protos := []string{r.Proto}
		if r.Proto == "both" {
			protos = []string{"tcp", "udp"}
		}
		for _, src := range r.sourceMatches() {
			for _, proto := range protos {
				match := fmt.Sprintf("%smeta l4proto %s ct original proto-dst { %s }", src, proto, strings.ReplaceAll(r.Ports, ",", ", "))
				if r.Action == "drop" {
					fmt.Fprintf(&b, "\t\t%s %s\n", match, logDrop("rule"+strconv.FormatInt(r.ID, 10)))
				}
				fmt.Fprintf(&b, "\t\t%s %s comment \"rule %d\"\n", match, r.Action, r.ID)
			}
		}
	}
	if c.Policy == "drop" {
		fmt.Fprintf(&b, "\t\t%s\n\t\tcounter drop\n", logDrop("policy"))
	}
	b.WriteString("\t}\n}\n")
	return b.String(), nil
}

// DropPrefix starts the kernel log line of every logged drop.
const DropPrefix = "lmcwhm-drop "

// logDrop logs a packet that the next rule drops, at most 10 a second.
func logDrop(reason string) string {
	return fmt.Sprintf("limit rate 10/second burst 20 packets log prefix \"%s%s \" level info", DropPrefix, reason)
}

func (sv *Service) run(ctx context.Context, script string, args ...string) error {
	if !sv.Available() {
		return ErrNoNft
	}
	cmd := exec.CommandContext(ctx, sv.nft, append(args, "-f", "-")...)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNftRejects, strings.TrimSpace(string(out)))
	}
	return nil
}

// install replaces the table atomically (one nft transaction), after a dry run.
func (sv *Service) install(ctx context.Context, c Config) (err error) {
	sv.applyMu.Lock()
	defer sv.applyMu.Unlock()
	revision := sv.MarkPending("kernel")
	defer func() {
		sv.needsApply.Store(err != nil)
		if err == nil {
			sv.captureKernel(ctx, c)
		}
		sv.RecordApply("kernel", revision, c.Enabled, err)
	}()
	if !c.Enabled {
		return sv.run(ctx, fmt.Sprintf("table inet %[1]s\ndelete table inet %[1]s\n", Table))
	}
	rs, err := sv.Ruleset(ctx, c)
	if err != nil {
		return err
	}
	script := fmt.Sprintf("table inet %[1]s\ndelete table inet %[1]s\n", Table) + rs
	if err := sv.run(ctx, script, "-c"); err != nil {
		return err
	}
	return sv.run(ctx, script)
}

// Apply installs the current configuration; see Update for the drop guard.
func (sv *Service) Apply(ctx context.Context) (bool, error) {
	c, err := sv.Config(ctx)
	if err != nil {
		return false, err
	}
	return sv.applyGuarded(ctx, c)
}

func (sv *Service) applyGuarded(ctx context.Context, c Config) (bool, error) {
	sv.listsChanged()
	if !sv.Available() {
		if !c.Enabled {
			return false, nil
		}
		return false, ErrNoNft
	}
	if err := sv.install(ctx, c); err != nil {
		return false, err
	}
	if !c.Enabled || c.Policy != "drop" {
		sv.disarm()
		if c.Unconfirmed {
			c.Unconfirmed = false
			sv.saveConfig(ctx, c)
		}
		return false, nil
	}
	c.Unconfirmed = true
	if err := sv.saveConfig(ctx, c); err != nil {
		return false, err
	}
	sv.arm()
	return true, nil
}

func (sv *Service) arm() {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.revert != nil {
		sv.revert.Stop()
	}
	sv.pending, sv.armedAt = true, time.Now()
	sv.revert = time.AfterFunc(ConfirmWindow, func() {
		sv.mu.Lock()
		if !sv.pending {
			sv.mu.Unlock()
			return
		}
		sv.pending = false
		sv.mu.Unlock()
		ctx := context.Background()
		c, err := sv.Config(ctx)
		if err != nil {
			return
		}
		c.Policy, c.Unconfirmed = "accept", false
		sv.saveConfig(ctx, c)
		if err := sv.install(ctx, c); err != nil {
			sv.logf("firewall revert", "err", err)
			return
		}
		sv.logf("firewall: drop policy not confirmed, reverted to accept")
	})
}

func (sv *Service) disarm() {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.revert != nil {
		sv.revert.Stop()
	}
	sv.pending = false
}

// Pending reports whether a change still waits for confirmation.
func (sv *Service) Pending() bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.pending
}

// ErrOldConnection: a confirmation over a connection opened before the
// ruleset changed proves nothing (established connections are accepted).
var ErrOldConnection = errors.New("fw.confirm_old_connection")

// Confirm keeps the applied ruleset: the browser could still reach the panel
// over a connection opened at connStart (after the change).
func (sv *Service) Confirm(ctx context.Context, connStart time.Time) error {
	sv.mu.Lock()
	if !sv.pending {
		sv.mu.Unlock()
		return ErrNoPending
	}
	if connStart.Before(sv.armedAt) {
		sv.mu.Unlock()
		return ErrOldConnection
	}
	sv.pending = false
	sv.revert.Stop()
	sv.mu.Unlock()
	c, err := sv.Config(ctx)
	if err != nil {
		return err
	}
	c.Unconfirmed = false
	return sv.saveConfig(ctx, c)
}

// Boot reinstalls the table after a reboot (nftables state is not persistent)
// and expires temporary entries every minute.
func (sv *Service) Boot(ctx context.Context) {
	c, err := sv.Config(ctx)
	if err == nil && c.Unconfirmed {
		// The panel restarted before a drop policy was confirmed.
		c.Policy, c.Unconfirmed = "accept", false
		sv.saveConfig(ctx, c)
		sv.logf("firewall: unconfirmed drop policy reverted to accept at start")
	}
	if err := sv.seedSystem(ctx); err != nil {
		sv.logf("firewall: system rules", "err", err)
	}
	if err := sv.InstallForwards(ctx); err != nil {
		sv.logf("firewall: port forwards", "err", err)
	}
	if err == nil && sv.Available() {
		if err := sv.install(ctx, c); err != nil {
			sv.logf("firewall boot", "err", err)
		}
	}
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				sv.expirePolicy(ctx, time.Now().Unix())
				if sv.needsApply.Load() {
					if c, err := sv.Config(ctx); err == nil && sv.Available() {
						if err := sv.install(ctx, c); err != nil {
							sv.logf("firewall retry", "err", err)
						}
					}
				}
				// Single addresses time out in the kernel on their own; a range
				// or an expired manual allow needs a new ruleset.
				var ranges, manual int
				now := time.Now().Unix()
				sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM fw_ips WHERE expires_at > 0 AND expires_at <= ? AND (ip LIKE '%/%' OR source = 'manual')`, now).Scan(&ranges)
				sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM fw_ips WHERE source='manual' AND expires_at>0 AND expires_at<=?`, now).Scan(&manual)
				res, err := sv.st.DB.ExecContext(ctx, `DELETE FROM fw_ips WHERE expires_at > 0 AND expires_at <= ?`, now)
				if err == nil {
					if n, _ := res.RowsAffected(); n > 0 {
						if manual > 0 {
							sv.blocksChanged()
						}
						if ranges > 0 {
							if err := sv.applyBans(ctx); err != nil {
								sv.logf("firewall expiry", "err", err)
							}
						} else {
							sv.listsChanged()
						}
					}
				}
			}
		}
	}()
}

// Live returns `nft list table` for the status view.
func (sv *Service) Live(ctx context.Context) string {
	if !sv.Available() {
		return ""
	}
	out, _ := exec.CommandContext(ctx, sv.nft, "list", "table", "inet", Table).CombinedOutput()
	return string(out)
}

// Ban is one entry of a bulk update (CrowdSec decision stream).
type Ban struct {
	IP     string
	TTL    time.Duration
	Remark string
}

// SyncBans adds and removes temporary blocks of one source in a single
// transaction and reloads the ruleset once (the community blocklist alone
// can carry tens of thousands of addresses).
func (sv *Service) SyncBans(ctx context.Context, source string, add []Ban, remove []string) error {
	if len(add) == 0 && len(remove) == 0 {
		return nil
	}
	// Read before the transaction: the store has a single connection.
	allowP := sv.self()
	if ips, err := sv.IPs(ctx, "allow"); err == nil {
		for _, x := range ips {
			if p, _, err := NormIP(x.IP); err == nil {
				allowP = append(allowP, p)
			}
		}
	}
	tx, err := sv.st.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now()
	for _, ip := range remove {
		if _, norm, err := NormIP(ip); err == nil {
			tx.ExecContext(ctx, `DELETE FROM fw_ips WHERE ip = ? AND list = 'block' AND source = ?`, norm, source)
		}
	}
	for _, b := range add {
		p, norm, err := NormIP(b.IP)
		if err != nil || b.TTL <= 0 || coveredBy(p, allowP) {
			continue // allowed addresses are never banned
		}
		// Update only this source; other memberships keep their own expiry.
		if _, err := tx.ExecContext(ctx, `INSERT INTO fw_ips(ip, list, source, remark, expires_at, created_at) VALUES(?, 'block', ?, ?, ?, ?)
			ON CONFLICT(ip, list, source) DO UPDATE SET expires_at = excluded.expires_at, remark = excluded.remark
			WHERE fw_ips.source = excluded.source`, norm, source, b.Remark, now.Add(b.TTL).Unix(), now.Unix()); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return sv.applyBans(ctx)
}

// applyBans reinstalls the ruleset after only ban entries changed. It does
// not arm the drop-policy confirmation: bans cannot be what locks the admin
// out (the allow list is matched first), and nobody is there to confirm a
// background sync, so arming would revert "drop" to "accept".
func (sv *Service) applyBans(ctx context.Context) error {
	sv.listsChanged()
	c, err := sv.Config(ctx)
	if err != nil || !c.Enabled || !sv.Available() {
		return err
	}
	return sv.install(ctx, c)
}
