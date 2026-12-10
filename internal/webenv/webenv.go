// Package webenv owns the web-serving stack: the HAProxy SNI edge on :80/:443,
// the shared Nginx, and one PHP-FPM container per PHP version. Every config
// file is rendered from the site list, so Apply() is idempotent and repairs drift.
package webenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/dockerx"
	"github.com/wilsonstar90/lmcwhm/internal/tlsutil"
)

//go:embed templates/*.tmpl
var tmplFS embed.FS

var tmpl = template.Must(template.New("").Funcs(template.FuncMap{"hostcond": vclHostCond, "proxyHeader": proxyHeader}).ParseFS(tmplFS, "templates/*.tmpl"))

const (
	HAProxyImage = "haproxy:3.0"
	NginxImage   = "nginx:stable"

	// WAFImage is nginx with ModSecurity v3 and the OWASP Core Rule Set (LTS),
	// used instead of NginxImage while the WAF is on.
	WAFImage    = "owasp/modsecurity-crs:4.25.2-nginx-202610180210-lts"
	HAProxyName = "lmcwhm-haproxy"
	NginxName   = "lmcwhm-nginx"

	NginxPort = 8080 // loopback only
	GRPCPort  = 8081 // loopback only: nginx's HTTP/2 (h2c) listener for gRPC sites
	ACMEPort  = 8899 // loopback only; served by the panel process
)

// PHPVersions supported by the stack (7.4–8.1 are end-of-life upstream).
var PHPVersions = []string{"8.4", "8.3", "8.2", "8.1", "8.0", "7.4"}

func ValidPHP(v string) bool {
	for _, x := range PHPVersions {
		if x == v {
			return true
		}
	}
	return false
}

// PHPPort maps "8.3" -> 9083.
func PHPPort(v string) int {
	return 9000 + int(v[0]-'0')*10 + int(v[2]-'0')
}

func PHPName(v string) string { return "lmcwhm-php" + strings.ReplaceAll(v, ".", "") }

// The tag suffix is bumped when the Dockerfile changes, so upgrades rebuild.
func PHPImage(v string) string { return "lmcwhm/php:" + v + "-2" }

// Site is what the stack needs to know about a website.
type Site struct {
	Domain     string
	Aliases    []string
	Type       string // "php" | "static" | "node" | "python" | "java" | "proxy"
	PHPVersion string
	Root       string
	Stopped    bool
	ForceHTTPS bool
	HSTS       bool
	HasCert    bool
	// WAFOff turns ModSecurity off for this site; WAFExclude removes CRS rules by ID.
	WAFOff     bool
	WAFExclude []string
	// Upstream is the URL nginx proxies to (runtime projects and proxies).
	Upstream string
	// Passthrough sends the raw TLS stream for every host to Upstream
	// (host:port) instead of terminating it; nginx is not involved.
	Passthrough bool
	// Redirect answers every request with a redirect to this URL (with the
	// request path appended when RedirectPath).
	Redirect     string
	RedirectCode int
	RedirectPath bool
	Advanced     Advanced
	// StopPage is the error page (file name, without ".html") a stopped
	// site answers with (503); "" answers 404.
	StopPage     string
	StopAllowIPs []string
	StopHTML     string
	// Index files, rewrite rules (偽靜態) replacing the default "location /",
	// and directives added to the server block.
	Index   []string
	Rewrite string
	Custom  string
}

// DefaultIndex is the index directive when a site sets none.
var DefaultIndex = []string{"index.php", "index.html", "index.htm", "default.php", "default.htm", "default.html"}

func (s Site) Hosts() []string { return append([]string{s.Domain}, s.Aliases...) }

// IsGRPC reports whether an upstream URL is a gRPC service (grpc:// is
// plain HTTP/2, grpcs:// HTTP/2 over TLS).
func IsGRPC(upstream string) bool {
	return strings.HasPrefix(upstream, "grpc://") || strings.HasPrefix(upstream, "grpcs://")
}

// grpc: the site proxies gRPC (end-to-end HTTP/2), when the panel allows it.
func (s Site) grpc(on bool) bool {
	return on && !s.Passthrough && (!s.Stopped || len(s.StopAllowIPs) > 0) && IsGRPC(s.Upstream)
}

func (e *Env) grpcOn() bool { return e.GRPC != nil && e.GRPC() }

// Passthrough routes a hostname's raw TLS stream to Target.
type Passthrough struct {
	Host          string
	Target        string
	ProxyProtocol bool
}

type Env struct {
	SiteBans func() (map[string]string, error)
	Home     string // /opt/lmcwhm
	WWWRoot  string // /www/wwwroot
	WWWLogs  string // /www/wwwlogs
	Timezone string
	// SiteDir returns where new sites are created ("" or nil = WWWRoot).
	SiteDir func() string
	// ExtraRoots are further site directories outside WWWRoot; nginx and PHP
	// see each at the same path.
	ExtraRoots func() []string
	// GRPC reports whether websites may proxy gRPC (面板設定; nil = no).
	GRPC func() bool
	// WAF returns the current WAF settings (nil = off).
	WAF func() WAFSettings
	// CDN returns the proxies trusted for the visitor's address (nil = Cloudflare only).
	CDN func() CDN
	// Patterns returns the User-Agent / URL black and white lists.
	Patterns func() []PatternList
	// Protection returns the website protection and dedicated rules.
	Protection  func() Protection
	CustomRules func() (HTTPRulePolicy, error)
	// ErrorPages returns the custom 4xx / 5xx pages.
	ErrorPages func() ErrorPages
}

// WAFSettings drive ModSecurity + OWASP CRS in the nginx container.
type WAFSettings struct {
	Enabled  bool   `json:"enabled"`
	Engine   string `json:"engine"`   // On | DetectionOnly
	Paranoia int    `json:"paranoia"` // 1-4
	Anomaly  int    `json:"anomaly"`  // inbound anomaly score threshold (CRS default 5)
	// Disabled CRS rule IDs (every site).
	Disabled []string `json:"disabled"`
}

func (e *Env) waf() WAFSettings {
	if e.WAF == nil {
		return WAFSettings{}
	}
	w := e.WAF()
	if w.Engine != "DetectionOnly" {
		w.Engine = "On"
	}
	w.Paranoia = min(max(w.Paranoia, 1), 4)
	if w.Anomaly <= 0 {
		w.Anomaly = 5
	}
	return w
}

// WAFLog is ModSecurity's JSON audit log (one transaction per line).
func (e *Env) WAFLog() string { return filepath.Join(e.WWWLogs, "waf", "audit.log") }

// nginxConfDir is where the generated nginx.conf and conf.d are mounted in
// the container (both images), started with -c so the image's own config and
// templates are left alone.
const nginxConfDir = "/etc/nginx/lmcwhm"

var nginxConf = []string{"-c", nginxConfDir + "/nginx.conf"}

// nginxArgs is the `docker run` tail of the nginx container.
func (e *Env) nginxArgs() []string {
	a := []string{
		"--network", "host",
		"-v", e.NginxDir() + ":" + nginxConfDir + ":ro",
	}
	// Same order as before extra roots existed, so upgrades keep the container.
	a = append(append(a, e.rootMounts()...), "-v", e.WWWLogs+":"+e.WWWLogs)
	image := NginxImage
	if w := e.waf(); w.Enabled {
		image = WAFImage
		// The CRS image's entrypoint writes ModSecurity / CRS settings from these.
		a = append(a, "--user", "0",
			"-e", "MODSEC_RULE_ENGINE="+w.Engine,
			"-e", fmt.Sprintf("PARANOIA=%d", w.Paranoia), "-e", fmt.Sprintf("BLOCKING_PARANOIA=%d", w.Paranoia),
			"-e", fmt.Sprintf("ANOMALY_INBOUND=%d", w.Anomaly), "-e", "ANOMALY_OUTBOUND=4",
			"-e", "MODSEC_AUDIT_ENGINE=RelevantOnly", "-e", "MODSEC_AUDIT_LOG_FORMAT=JSON", "-e", "MODSEC_AUDIT_LOG_TYPE=Serial",
			"-e", "MODSEC_AUDIT_LOG="+e.WAFLog(),
			// Match nginx's client_max_body_size instead of rejecting uploads over 13 MB.
			"-e", "MODSEC_REQ_BODY_LIMIT=134217728", "-e", "MODSEC_REQ_BODY_LIMIT_ACTION=ProcessPartial",
			"-e", "PORT=8081", "-e", "SSL_PORT=8444", // the image's own (unused) server blocks
			"--health-cmd", fmt.Sprintf("curl -fsS http://127.0.0.1:%d/healthz", NginxPort),
		)
	}
	return append(append(a, image, "nginx"), append(nginxConf, "-g", "daemon off;")...)
}

func New(home string) *Env {
	root := os.Getenv("LMCWHM_WWW")
	if root == "" {
		root = "/www"
	}
	return &Env{Home: home, WWWRoot: filepath.Join(root, "wwwroot"), WWWLogs: filepath.Join(root, "wwwlogs"), Timezone: "UTC"}
}

func (e *Env) EdgeDir() string  { return filepath.Join(e.Home, "edge") }
func (e *Env) CertDir() string  { return filepath.Join(e.EdgeDir(), "certs") }
func (e *Env) NginxDir() string { return filepath.Join(e.Home, "web", "nginx") }

// MySQLSocket is where PHP finds the MySQL / MariaDB socket: DB_HOST
// 'localhost' means the socket to PHP, not 127.0.0.1.
const MySQLSocket = "/run/mysqld/mysqld.sock"

// MySQLSocketDir is the host directory holding the socket of the MySQL or
// MariaDB on port 3306; it is mounted into every PHP container.
func MySQLSocketDir(home string) string { return filepath.Join(home, "run", "mysqld") }
func (e *Env) PHPDir(v string) string {
	return filepath.Join(e.Home, "web", "php", strings.ReplaceAll(v, ".", ""))
}

// CertPath is the combined cert+key PEM HAProxy loads for a domain.
func (e *Env) CertPath(domain string) string { return filepath.Join(e.CertDir(), domain+".pem") }

// SiteRoot is the default document root for a domain.
func (e *Env) SiteRoot(domain string) string {
	base := e.WWWRoot
	if e.SiteDir != nil {
		if d := e.SiteDir(); d != "" {
			base = d
		}
	}
	return filepath.Join(base, domain)
}

// rootMounts mounts WWWRoot and every extra site directory not inside it.
func (e *Env) rootMounts() []string {
	a := []string{"-v", e.WWWRoot + ":" + e.WWWRoot}
	if e.ExtraRoots == nil {
		return a
	}
	roots := e.ExtraRoots()
	sort.Strings(roots)
	seen := map[string]bool{}
	for _, r := range roots {
		if r == "" || seen[r] || r == e.WWWRoot || strings.HasPrefix(r, e.WWWRoot+"/") {
			continue
		}
		seen[r] = true
		a = append(a, "-v", r+":"+r)
	}
	return a
}

func render(name string, data any) ([]byte, error) {
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ---- status ----

type ServiceStatus struct {
	Name  string `json:"name"`
	Image string `json:"image"`
	State string `json:"state"` // running / exited / "" (missing)
}

type Status struct {
	Docker    bool            `json:"docker"`
	Installed bool            `json:"installed"`
	Services  []ServiceStatus `json:"services"`
	PHP       []ServiceStatus `json:"php"`
}

func (e *Env) Status(ctx context.Context) Status {
	st := Status{Docker: dockerx.Available(ctx)}
	if !st.Docker {
		return st
	}
	st.Services = []ServiceStatus{
		{Name: HAProxyName, Image: HAProxyImage, State: dockerx.State(ctx, HAProxyName)},
		{Name: NginxName, Image: NginxImage, State: dockerx.State(ctx, NginxName)},
	}
	st.Installed = st.Services[0].State != "" && st.Services[1].State != ""
	if vs := dockerx.State(ctx, VarnishName); vs != "" {
		st.Services = append(st.Services, ServiceStatus{Name: VarnishName, Image: VarnishImage, State: vs})
	}
	for _, v := range PHPVersions {
		if s := dockerx.State(ctx, PHPName(v)); s != "" {
			st.PHP = append(st.PHP, ServiceStatus{Name: v, Image: PHPImage(v), State: s})
		}
	}
	return st
}

// Installed reports whether the edge and nginx containers exist.
func (e *Env) Installed(ctx context.Context) bool {
	return dockerx.State(ctx, HAProxyName) != "" && dockerx.State(ctx, NginxName) != ""
}

// ---- install / ensure ----

var ErrPortBusy = errors.New("web.port_busy")

func portFree(port int) bool {
	for _, network := range []string{"tcp4", "tcp6"} {
		ln, err := net.Listen(network, fmt.Sprintf(":%d", port))
		if err != nil {
			if network == "tcp6" && strings.Contains(err.Error(), "address family") {
				continue // host without IPv6
			}
			return false
		}
		ln.Close()
	}
	return true
}

// hasIPv6 reports whether the host can bind IPv6 sockets.
func hasIPv6() bool {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// Ensure installs/starts the edge and nginx, writing base configs. Safe to repeat.
func (e *Env) Ensure(ctx context.Context, sites []Site, pass []Passthrough, log func(string, ...any)) error {
	if !dockerx.Available(ctx) {
		return dockerx.ErrNoDocker
	}
	for _, d := range []string{e.CertDir(), filepath.Join(e.EdgeDir(), "maps"), filepath.Join(e.EdgeDir(), "run"),
		filepath.Join(e.NginxDir(), "conf.d"), e.WWWRoot, e.WWWLogs, filepath.Dir(e.WAFLog())} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	// nginx workers (uid 101 in both images) may write the WAF audit log.
	os.Chown(filepath.Dir(e.WAFLog()), 101, 101)
	if err := e.ensureDefaultCert(); err != nil {
		return err
	}
	// Configs first so the containers start with a valid setup.
	if err := e.writeEdge(sites, pass); err != nil {
		return err
	}
	if err := e.writeNginx(sites); err != nil {
		return err
	}

	nginxImage := NginxImage
	if e.waf().Enabled {
		nginxImage = WAFImage
	}
	for _, img := range []string{HAProxyImage, nginxImage} {
		if !dockerx.ImageExists(ctx, img) {
			log("pulling %s", img)
			if _, err := dockerx.Run(ctx, "pull", "-q", img); err != nil {
				return err
			}
		}
	}

	if err := EnsureContainer(ctx, log, NginxName, e.nginxArgs(), nil, true); err != nil {
		return err
	}
	return EnsureContainer(ctx, log, HAProxyName, []string{
		"--network", "host", "--user", "0",
		"-v", e.EdgeDir() + ":" + e.EdgeDir(),
		HAProxyImage,
		"haproxy", "-W", "-db", "-f", filepath.Join(e.EdgeDir(), "haproxy.cfg"),
	}, []int{80, 443}, true)
}

// EnsureContainer makes sure container name runs with exactly args. A hash of
// the arguments is stored as a label, so changed settings recreate it. With
// wait, it returns only once the container stays up; otherwise a crash-looping
// container (e.g. a project whose code is not uploaded yet) is not an error.
func EnsureContainer(ctx context.Context, log func(string, ...any), name string, args []string, ports []int, wait bool) error {
	sum := sha256.Sum256([]byte(strings.Join(args, "\x00")))
	spec := hex.EncodeToString(sum[:8])
	state := dockerx.State(ctx, name)
	if state != "" && dockerx.Label(ctx, name, "lmcwhm.spec") != spec {
		log("recreating container %s (configuration changed)", name)
		if err := dockerx.Remove(ctx, name); err != nil {
			return err
		}
		state = ""
	}
	switch state {
	case "running":
		return nil
	case "":
		waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := waitPortFree(waitCtx, ports); err != nil {
			return err
		}
		log("creating container %s", name)
		run := append([]string{"run", "-d", "--name", name, "--restart", "always",
			"--ulimit", "nofile=1048576:1048576",
			"--label", "lmcwhm.managed=true", "--label", "lmcwhm.spec=" + spec}, args...)
		if _, err := dockerx.Run(ctx, run...); err != nil {
			return err
		}
	default:
		log("starting container %s", name)
		if _, err := dockerx.Run(ctx, "start", name); err != nil {
			return err
		}
	}
	if !wait {
		return nil
	}
	return waitRunning(ctx, name)
}

func waitPortFree(ctx context.Context, ports []int) error {
	for {
		busy := 0
		for _, p := range ports {
			if !portFree(p) {
				busy = p
				break
			}
		}
		if busy == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %d", ErrPortBusy, busy)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// waitRunning waits until the container stays up; a crash loop is reported with its logs.
func waitRunning(ctx context.Context, name string) error {
	ok := 0
	for i := 0; i < 40; i++ {
		if dockerx.State(ctx, name) == "running" {
			if ok++; ok >= 3 {
				return nil
			}
		} else {
			ok = 0
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("container %s is not running: %s", name, dockerx.Logs(ctx, name, 20))
}

// ---- config rendering ----

// PortFree reports whether nothing listens on port (IPv4 and IPv6).
func PortFree(port int) bool { return portFree(port) }

func (e *Env) ensureDefaultCert() error {
	p := filepath.Join(e.CertDir(), "default.pem")
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	dir, err := os.MkdirTemp("", "lmcwhm-default-cert")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := tlsutil.GenerateSelfSigned(dir, []string{"lmcwhm.invalid"}); err != nil {
		return err
	}
	crt, _ := os.ReadFile(filepath.Join(dir, tlsutil.CertFile))
	key, _ := os.ReadFile(filepath.Join(dir, tlsutil.KeyFile))
	return os.WriteFile(p, append(crt, key...), 0o600)
}

// Host maps come in pairs, read by HAProxy in this order: <name>_exact.map
// (map_str, exact hostnames) and <name>_wild.map (map_end, "*.a.com" stored as
// ".a.com", longest suffix first). An exact hostname therefore always wins
// over a wildcard, and a deeper wildcard over a shallower one, like nginx's
// server_name. MatchHost applies the same rules in Go.
func hostMaps(name string, entries map[string]string, files map[string][]byte) {
	var exact, wild []string
	for h, v := range entries {
		if strings.HasPrefix(h, "*.") {
			wild = append(wild, h[1:]+" "+v)
		} else {
			exact = append(exact, h+" "+v)
		}
	}
	sort.Strings(exact)
	sort.Slice(wild, func(i, j int) bool {
		a, b := strings.Fields(wild[i])[0], strings.Fields(wild[j])[0]
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		return a < b
	})
	files["maps/"+name+"_exact.map"] = []byte(strings.Join(exact, "\n") + "\n")
	files["maps/"+name+"_wild.map"] = []byte(strings.Join(wild, "\n") + "\n")
}

// MatchHost returns the pattern (an exact hostname or "*.suffix") that routes
// host, or "" when none does (the default route).
func MatchHost(patterns []string, host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	best := ""
	for _, p := range patterns {
		p = strings.ToLower(p)
		if p == host {
			return p
		}
		if strings.HasPrefix(p, "*.") && strings.HasSuffix(host, p[1:]) && len(p) > len(best) {
			best = p
		}
	}
	return best
}

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

type edgeData struct {
	CustomConfig string
	Spiders      []SpiderGroup
	Dir          string
	IPv6         bool
	ACMEPort     int
	NginxPort    int
	VarnishPort  int
	Passthrough  []passBackend
	CDNHeaders   []string // the custom CDN's address headers (none = no custom CDN)
	Tunnel       bool     // trust loopback cloudflared peers
	CDNGroups    []cdnGroup
	Rules        []ruleData
	Body         bool // a rule reads the request body
	GRPC         bool // some site proxies gRPC (be_web_h2)
	GRPCPort     int
	BlockStatus  int
}

type passBackend struct {
	Backend, Target string
	ProxyProtocol   bool
}

func (e *Env) edgeFiles(sites []Site, pass []Passthrough) (map[string][]byte, error) {
	dir := e.EdgeDir()
	files := map[string][]byte{}

	crt := []string{filepath.Join(e.CertDir(), "default.pem")} // first entry = default certificate
	for _, s := range sites {
		if s.HasCert {
			if _, err := os.Stat(e.CertPath(s.Domain)); err == nil {
				crt = append(crt, e.CertPath(s.Domain))
			}
		}
	}
	files["crt-list.txt"] = []byte(strings.Join(crt, "\n") + "\n")

	// Every hostname gets an entry in each map (also "0" / be_terminate), so an
	// exact hostname is never captured by another site's wildcard.
	sni, fh, hsts, cache, grpc := map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}
	grpcOn, anyGRPC := e.grpcOn(), false
	for _, s := range sites {
		g := s.grpc(grpcOn)
		anyGRPC = anyGRPC || g
		for _, h := range s.Hosts() {
			h = strings.ToLower(h)
			sni[h] = "be_terminate"
			cache[h] = flag(s.cached() && !g)
			grpc[h] = flag(g)
			// Passthrough hosts terminate TLS at their backend, so plain HTTP always redirects.
			fh[h] = flag((!s.Stopped || len(s.StopAllowIPs) > 0) && (s.Passthrough || (s.ForceHTTPS && s.HasCert)))
			hsts[h] = flag((!s.Stopped || len(s.StopAllowIPs) > 0) && s.HSTS && s.HasCert)
		}
		if s.Passthrough && !s.Stopped {
			for _, h := range s.Hosts() {
				pass = append(pass, Passthrough{Host: h, Target: s.Upstream})
			}
		}
	}
	data := edgeData{Dir: dir, IPv6: hasIPv6(), ACMEPort: ACMEPort, NginxPort: NginxPort, GRPC: anyGRPC, GRPCPort: GRPCPort}
	backends := map[string]string{} // one backend per distinct target
	for _, p := range pass {
		key := fmt.Sprintf("%s|%v", p.Target, p.ProxyProtocol)
		be, ok := backends[key]
		if !ok {
			be = fmt.Sprintf("be_pass_%d", len(backends))
			backends[key] = be
			data.Passthrough = append(data.Passthrough, passBackend{Backend: be, Target: p.Target, ProxyProtocol: p.ProxyProtocol})
		}
		sni[strings.ToLower(p.Host)] = be
	}
	hostMaps("sni", sni, files)
	hostMaps("force_https", fh, files)
	hostMaps("hsts", hsts, files)
	hostMaps("grpc", grpc, files)
	hostMaps("cache", cache, files)
	securitySites := map[string]string{}
	for _, site := range sites {
		if !site.Passthrough {
			for _, host := range site.Hosts() {
				securitySites[strings.ToLower(host)] = site.Domain
			}
		}
	}
	hostMaps("security_site", securitySites, files)
	bans := map[string]string{}
	if e.SiteBans != nil {
		var err error
		bans, err = e.SiteBans()
		if err != nil {
			return nil, err
		}
	}
	files["maps/site_bans.map"] = siteBanBody(bans)
	c := e.cdn()
	data.Tunnel = c.Tunnel
	files["maps/cdn_cf.lst"], files["maps/cdn_custom.lst"] = cdnLists(c)
	e.patternFiles(files)
	data.Rules, data.Body = e.protectFiles(sites, files)
	cp, err := e.customPolicy()
	if err != nil {
		return nil, err
	}
	co, err := compileCustom(dir, cp)
	if err != nil {
		return nil, err
	}
	data.CustomConfig = co.Config
	for name, body := range co.Files {
		files[name] = body
	}
	for _, g := range e.protection().Spiders {
		if ValidCode(g.ID) {
			data.Spiders = append(data.Spiders, g)
		}
	}
	data.CDNGroups = e.cdnFiles(sites, files)
	data.BlockStatus = BlockStatus(e.protection().BlockStatus)
	if len(c.Ranges) > 0 {
		for _, h := range c.Headers {
			if ValidHeader(h) {
				data.CDNHeaders = append(data.CDNHeaders, h)
			}
		}
	}
	data.VarnishPort = VarnishPort
	cfg, err := render("haproxy.cfg.tmpl", data)
	if err != nil {
		return nil, err
	}
	files["haproxy.cfg"] = cfg
	return files, nil
}

func (e *Env) writeEdge(sites []Site, pass []Passthrough) error {
	files, err := e.edgeFiles(sites, pass)
	if err != nil {
		return err
	}
	if err := e.ensureLists(); err != nil {
		return err
	}
	for name, body := range files {
		if err := writeIfChanged(filepath.Join(e.EdgeDir(), name), body); err != nil {
			return err
		}
	}
	for _, old := range []string{"passthrough.map", "force_https.map", "hsts.map"} { // before v0.4
		os.Remove(filepath.Join(e.EdgeDir(), "maps", old))
	}
	return nil
}

func (e *Env) nginxFiles(sites []Site) (map[string][]byte, error) {
	protection := e.protection()
	files := map[string][]byte{}
	w := e.waf()
	ep := e.errorPages()
	responses, err := e.customResponses()
	if err != nil {
		return nil, err
	}
	customResponseConfig := customNginx(responses)
	for _, response := range responses {
		if response.Page != "" && ep.Pages[response.Page] == nil {
			return nil, ErrCustomRule
		}
	}
	for name, html := range ep.Pages {
		files["errors/"+name+".html"] = html
	}
	grpcOn := e.grpcOn()
	anyGRPC := false
	upstreams := []map[string]any{}
	upstreamSeen := map[string]bool{}
	for _, s := range sites {
		anyGRPC = anyGRPC || s.grpc(grpcOn)
		if s.Type == "php" {
			pool, _ := NormalizePHPPool(s.Advanced.PHPPool)
			name := PHPPoolName(s.PHPVersion, pool)
			if !upstreamSeen[name] {
				upstreamSeen[name] = true
				upstreams = append(upstreams, map[string]any{"Name": name, "Port": PHPPoolPort(s.PHPVersion, pool)})
			}
		}
	}
	main, err := render("nginx.conf.tmpl", map[string]any{"NginxPort": NginxPort, "GRPCPort": GRPCPort, "GRPC": anyGRPC, "WAF": w.Enabled, "ConfDir": nginxConfDir,
		"PHPUpstreams": upstreams, "ErrorPages": errorLines(ep, "", false), "CustomResponses": customResponseConfig, "HasCustomPages": len(responses) > 0, "ErrDir": errDir, "WAFDisabled": wafExclusions(w.Enabled, w.Disabled), "BlockStatuses": BlockStatuses})
	if err != nil {
		return nil, err
	}
	files["nginx.conf"] = main
	for _, s := range sites {
		if s.Passthrough {
			continue
		}
		phpUpstream := ""
		if s.Type == "php" {
			pool, _ := NormalizePHPPool(s.Advanced.PHPPool)
			phpUpstream = PHPPoolName(s.PHPVersion, pool)
		}
		index := s.Index
		if len(index) == 0 {
			index = DefaultIndex
		}
		var proxies []PathProxy
		for _, p := range s.Advanced.Proxies {
			if p.Enabled {
				proxies = append(proxies, p)
			}
		}
		stopPage := s.StopPage
		if ep.Pages[stopPage] == nil {
			stopPage = ""
		}
		if s.Stopped && s.StopHTML != "" {
			stopPage = zone("stop", s.Domain)
			files["errors/"+stopPage+".html"] = []byte(s.StopHTML)
		}
		if u := s.Advanced.BasicAuth; u != nil {
			files[filepath.Join("auth", s.Domain+".htpasswd")] = []byte(u.User + ":" + u.Hash + "\n")
		}
		for i, d := range s.Advanced.AuthDirs {
			files[filepath.Join("auth", fmt.Sprintf("%s.%d.htpasswd", s.Domain, i))] = []byte(d.User + ":" + d.Hash + "\n")
		}
		g := s.grpc(grpcOn)
		stopped := s.Stopped || (IsGRPC(s.Upstream) && !g)
		stopExceptions := s.Stopped && len(s.StopAllowIPs) > 0 && (!IsGRPC(s.Upstream) || g)
		errPages := errorLines(ep, s.Domain, s.Advanced.ErrorPages)
		if g {
			errPages = nil // gRPC clients read grpc-status, not HTML
		}
		v, err := render("vhost.conf.tmpl", map[string]any{
			"GRPC": g, "GRPCPort": GRPCPort, "WAF": w.Enabled,
			"Index": strings.Join(index, " "), "Rewrite": indent(s.Rewrite), "Custom": indent(s.Custom), "Proxies": proxies,
			"StopPage": stopPage, "StopHTML": s.StopHTML != "", "StopAllowIPs": s.StopAllowIPs, "StopExceptions": stopExceptions, "StopAll": stopped && !stopExceptions, "StopZone": zone("stop_ip", s.Domain), "AuthDir": authDir, "SrvZone": zone("srv", s.Domain), "HotlinkExt": s.Advanced.hotlinkExt(),
			"Domain": s.Domain, "ServerNames": strings.Join(s.Hosts(), " "), "Root": s.Root,
			// A gRPC site while gRPC is off cannot be proxied (proxy_pass has no grpc://).
			"LogDir": e.WWWLogs, "NginxPort": NginxPort, "PHPUpstream": phpUpstream, "Stopped": stopped,
			"Observe": protection.Sites[s.Domain].Observe, "Upstream": s.Upstream, "WAFOff": w.Enabled && s.WAFOff, "WAFExclude": wafExclusions(w.Enabled, s.WAFExclude),
			"Adv": s.Advanced, "ReqZone": zone("req", s.Domain), "ConnZone": zone("conn", s.Domain), "IPZone": zone("ip", s.Domain), "DenyUA": uaRegex(s.Advanced.DenyUA),
			"Redirect": s.Redirect, "RedirectCode": redirectCode(s.RedirectCode), "RedirectPath": s.RedirectPath,
			"BlockStatuses": BlockStatuses,
			"ErrorPages":    errPages, "CustomResponses": customResponseConfig, "HasCustomPages": len(responses) > 0, "ErrDir": errDir, "Intercept": ep.Intercept[s.Domain] && !g,
		})
		if err != nil {
			return nil, err
		}
		files[filepath.Join("conf.d", s.Domain+".conf")] = v
	}
	return files, nil
}

func redirectCode(c int) int {
	switch c {
	case 301, 302, 307, 308:
		return c
	}
	return 301
}

var ruleIDRe = regexp.MustCompile(`^\d{1,7}$`)

// wafExclusions renders per-site rule removals (IDs only, so nothing else can
// reach the ModSecurity directive).
func wafExclusions(on bool, ids []string) string {
	if !on {
		return ""
	}
	var ok []string
	for _, id := range ids {
		if ruleIDRe.MatchString(id) {
			ok = append(ok, id)
		}
	}
	return strings.Join(ok, " ")
}

func (e *Env) writeNginx(sites []Site) error {
	files, err := e.nginxFiles(sites)
	if err != nil {
		return err
	}
	// Remove vhosts of deleted sites and deleted error pages.
	for _, dir := range []string{"conf.d", "errors", "auth"} {
		entries, _ := os.ReadDir(filepath.Join(e.NginxDir(), dir))
		for _, ent := range entries {
			if _, keep := files[filepath.Join(dir, ent.Name())]; !keep {
				os.Remove(filepath.Join(e.NginxDir(), dir, ent.Name()))
			}
		}
	}
	for name, body := range files {
		if err := writeIfChanged(filepath.Join(e.NginxDir(), name), body); err != nil {
			return err
		}
	}
	return nil
}

// VhostConfig returns the rendered nginx config for one site (for display).
func (e *Env) VhostConfig(s Site) (string, error) {
	if s.Passthrough {
		return fmt.Sprintf("# %s: TLS passthrough to %s (no nginx config)\n", strings.Join(s.Hosts(), " "), s.Upstream), nil
	}
	files, err := e.nginxFiles([]Site{s})
	if err != nil {
		return "", err
	}
	return string(files[filepath.Join("conf.d", s.Domain+".conf")]), nil
}

// Apply renders configuration-only changes and avoids unnecessary reloads.
func (e *Env) Apply(ctx context.Context, sites []Site, pass []Passthrough) error {
	return e.apply(ctx, sites, pass, false)
}

// ApplyAfterEnsure preserves the established behavior for stack operations:
// Ensure may already have written new files, so the running workers still need reloading.
func (e *Env) ApplyAfterEnsure(ctx context.Context, sites []Site, pass []Passthrough) error {
	return e.apply(ctx, sites, pass, true)
}

// apply validates both proxies before changing either one. Existing HAProxy
// maps and ACLs can be updated through its runtime socket instead of workers.
func (e *Env) apply(ctx context.Context, sites []Site, pass []Passthrough, afterEnsure bool) error {
	// Prevent a failed render rollback from overwriting a newer runtime list/map.
	listsMu.Lock()
	defer listsMu.Unlock()
	if !e.Installed(ctx) {
		return errors.New("web.not_installed")
	}
	// Both proxies must use the same immutable custom-rule revision.
	if e.CustomRules != nil {
		policy, err := e.CustomRules()
		if err != nil {
			return err
		}
		local := *e
		local.CustomRules = func() (HTTPRulePolicy, error) { return policy, nil }
		e = &local
	}
	nsnap, err := snapshot(e.NginxDir())
	if err != nil {
		return err
	}
	esnap, err := snapshot(e.EdgeDir())
	if err != nil {
		return err
	}
	rollback := func() {
		restore(e.NginxDir(), nsnap)
		restore(e.EdgeDir(), esnap)
	}
	if err := e.writeNginx(sites); err != nil {
		rollback()
		return err
	}
	if err := e.writeEdge(sites, pass); err != nil {
		rollback()
		return err
	}
	nafter, err := snapshot(e.NginxDir())
	if err != nil {
		rollback()
		return err
	}
	eafter, err := snapshot(e.EdgeDir())
	if err != nil {
		rollback()
		return err
	}
	nginxChanged := afterEnsure || !snapshotsEqual(nsnap, nafter)
	edgeChanged := afterEnsure || !snapshotsEqual(esnap, eafter)

	if nginxChanged {
		if out, err := dockerx.Run(ctx, append([]string{"exec", NginxName, "nginx", "-t"}, nginxConf...)...); err != nil {
			rollback()
			return fmt.Errorf("nginx config test failed: %v %s", err, out)
		}
	}
	if edgeChanged {
		if _, err := dockerx.Run(ctx, "exec", HAProxyName, "haproxy", "-c", "-q", "-f", filepath.Join(e.EdgeDir(), "haproxy.cfg")); err != nil {
			rollback()
			return fmt.Errorf("haproxy config test failed: %w", err)
		}
	}
	if err := e.applyVarnish(ctx, sites, func(string, ...any) {}); err != nil {
		rollback()
		return err
	}
	if nginxChanged {
		if _, err := dockerx.Run(ctx, "restart", "-t", "15", NginxName); err != nil {
			return err
		}
		if err := waitRunning(ctx, NginxName); err != nil {
			return err
		}
	}
	if !edgeChanged {
		return nil
	}
	if !afterEnsure {
		if synced, err := e.syncRuntimeMaps(ctx, esnap, eafter); synced && err == nil {
			return nil
		}
	}
	if _, err := dockerx.Run(ctx, "kill", "-s", "USR2", HAProxyName); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	return nil
}

// ---- file helpers ----

func writeIfChanged(path string, body []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, body) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// snapshot captures the generated text files under dir (certs excluded) so a
// failed apply can be rolled back.
func snapshot(dir string) (map[string][]byte, error) {
	snap := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "certs" || d.Name() == "run" || d.Name() == "lists" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p)
		if err == nil {
			snap[p] = b
		}
		return nil
	})
	return snap, err
}

func restore(dir string, snap map[string][]byte) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.IsDir() && (d.Name() == "certs" || d.Name() == "run" || d.Name() == "lists") {
				return filepath.SkipDir
			}
			return nil
		}
		if _, ok := snap[p]; !ok {
			os.Remove(p)
		}
		return nil
	})
	for p, b := range snap {
		os.WriteFile(p, b, 0o644)
	}
}

// ApplyNginxGraceful changes only Nginx upstream routing and drains old workers.
func (e *Env) ApplyNginxGraceful(ctx context.Context, sites []Site) error {
	if !e.Installed(ctx) {
		return errors.New("web.not_installed")
	}
	before, err := snapshot(e.NginxDir())
	if err != nil {
		return err
	}
	if err := e.writeNginx(sites); err != nil {
		restore(e.NginxDir(), before)
		return err
	}
	after, err := snapshot(e.NginxDir())
	if err != nil {
		restore(e.NginxDir(), before)
		return err
	}
	if snapshotsEqual(before, after) {
		return nil
	}
	if out, err := dockerx.Run(ctx, append([]string{"exec", NginxName, "nginx", "-t"}, nginxConf...)...); err != nil {
		restore(e.NginxDir(), before)
		return fmt.Errorf("nginx config test failed: %v %s", err, out)
	}
	if _, err := dockerx.Run(ctx, "kill", "-s", "HUP", NginxName); err != nil {
		restore(e.NginxDir(), before)
		return err
	}
	if err := waitRunning(ctx, NginxName); err != nil {
		restore(e.NginxDir(), before)
		_, _ = dockerx.Run(ctx, "kill", "-s", "HUP", NginxName)
		return err
	}
	return nil
}
