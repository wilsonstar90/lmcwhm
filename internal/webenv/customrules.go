package webenv

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var ErrCustomRule = errors.New("customrules.invalid_rule")
var cookieNameRe = regexp.MustCompile(`^[A-Za-z0-9_.~-]{1,128}$`)
var customID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// HTTPExpression is a bounded boolean tree. Exactly one group or one leaf is used.
type HTTPExpression struct {
	All         []HTTPExpression `json:"all,omitempty"`
	Any         []HTTPExpression `json:"any,omitempty"`
	Not         *HTTPExpression  `json:"not,omitempty"`
	Field       string           `json:"field,omitempty"`
	Op          string           `json:"op,omitempty"`
	Values      []string         `json:"values,omitempty"`
	Header      string           `json:"header,omitempty"`
	CookieName  string           `json:"cookie_name,omitempty"`
	Negate      bool             `json:"negate,omitempty"`
	ValueSyntax string           `json:"value_syntax,omitempty"`
	IgnoreCase  bool             `json:"ignore_case,omitempty"`
}
type HTTPRule struct {
	ID          string         `json:"id"`
	Revision    int            `json:"revision"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Enabled     bool           `json:"enabled"`
	Sites       []string       `json:"sites"`          // canonical site domains; empty = all HTTP sites
	Mode        string         `json:"mode"`           // observe | enforce
	Action      string         `json:"action"`         // pass | block | log | skip | redirect
	Skip        []string       `json:"skip,omitempty"` // custom | dedicated | crawler | idc | cc | waf
	Status      int            `json:"status"`
	PageID      int64          `json:"page_id"`
	Redirect    string         `json:"redirect,omitempty"`
	ExpiresAt   int64          `json:"expires_at"`
	When        HTTPExpression `json:"when"`
}
type HTTPIPList struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	IPs  []string `json:"ips"`
}
type HTTPRuleset struct {
	Rules []HTTPRule   `json:"rules"`
	Lists []HTTPIPList `json:"lists"`
}
type HTTPSource struct {
	Group     string `json:"group"`
	Available bool   `json:"available"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Applied   bool   `json:"applied"`
	Count     int    `json:"count"`
}
type HTTPRulePolicy struct {
	Rules   []HTTPRule
	Sources map[string][]string
	// Geo returns matching and known ranges; missing data never matches a negation.
	Geo func(field string, values []string) (matching, known []string)
}
type CustomResponse struct {
	Token, Action, Target string
	Status                int
	Page                  string
}
type customOutput struct {
	Config    string
	Responses []CustomResponse
	Files     map[string][]byte
	Dynamic   map[string]bool
}

func ValidCustomID(s string) bool { return customID.MatchString(s) }
func customValue(s string) bool {
	return s != "" && len(s) <= 512 && strings.IndexFunc(s, unicode.IsControl) < 0
}
func ValidateHTTPRuleset(set HTTPRuleset) error {
	if len(set.Rules) > 100 || len(set.Lists) > 100 {
		return ErrCustomRule
	}
	ids := map[string]bool{}
	for _, l := range set.Lists {
		if !ValidCustomID(l.ID) || ids[l.ID] || strings.TrimSpace(l.Name) == "" || len(l.Name) > 120 || len(l.IPs) > 20000 {
			return ErrCustomRule
		}
		ids[l.ID] = true
		for _, s := range l.IPs {
			if _, e := netip.ParsePrefix(s); e != nil {
				if _, e = netip.ParseAddr(s); e != nil {
					return ErrCustomRule
				}
			}
		}
	}
	ids = map[string]bool{}
	for _, r := range set.Rules {
		if !ValidCustomID(r.ID) || ids[r.ID] || strings.TrimSpace(r.Name) == "" || len(r.Name) > 120 || len(r.Description) > 500 || len(r.Sites) > 200 || r.ExpiresAt < 0 || r.PageID < 0 {
			return ErrCustomRule
		}
		ids[r.ID] = true
		if r.Mode != "observe" && r.Mode != "enforce" {
			return ErrCustomRule
		}
		if !slices.Contains([]string{"pass", "block", "log", "skip", "redirect"}, r.Action) {
			return ErrCustomRule
		}
		if r.Action == "block" {
			if BlockStatus(r.Status) != r.Status || r.Status == 444 && r.PageID != 0 {
				return ErrCustomRule
			}
		} else if r.PageID != 0 {
			return ErrCustomRule
		}
		if r.Action == "redirect" {
			u, e := url.Parse(r.Redirect)
			if e != nil || !customValue(r.Redirect) || u.User != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || !slices.Contains([]int{301, 302, 307, 308}, r.Status) || strings.ContainsAny(r.Redirect, `"{}\\; $`) {
				return ErrCustomRule
			}
		} else if r.Redirect != "" {
			return ErrCustomRule
		}
		if r.Action == "skip" && len(r.Skip) == 0 {
			return ErrCustomRule
		}
		for _, s := range r.Skip {
			if !slices.Contains([]string{"custom", "dedicated", "crawler", "idc", "cc", "waf"}, s) {
				return ErrCustomRule
			}
		}
		n := 0
		if err := validateHTTPExpr(r.When, 0, &n); err != nil {
			return err
		}
	}
	return nil
}
func validateHTTPExpr(x HTTPExpression, depth int, n *int) error {
	*n++
	if depth > 6 || *n > 64 {
		return ErrCustomRule
	}
	groups := 0
	if x.All != nil {
		groups++
	}
	if x.Any != nil {
		groups++
	}
	if x.Not != nil {
		groups++
	}
	if x.Field != "" {
		groups++
	}
	if groups != 1 {
		return ErrCustomRule
	}
	if x.Field == "" {
		if x.Op != "" || len(x.Values) > 0 || x.Header != "" || x.CookieName != "" || x.Negate || x.ValueSyntax != "" {
			return ErrCustomRule
		}
		if x.Not != nil {
			return validateHTTPExpr(*x.Not, depth+1, n)
		}
		children := x.All
		if children == nil {
			children = x.Any
		}
		if len(children) == 0 || len(children) > 16 {
			return ErrCustomRule
		}
		for _, c := range children {
			if e := validateHTTPExpr(c, depth+1, n); e != nil {
				return e
			}
		}
		return nil
	}
	exists := x.Field == "cookie" && x.Op == "exists"
	if exists && len(x.Values) != 0 {
		return ErrCustomRule
	}
	if !exists && (len(x.Values) == 0 || len(x.Values) > 100) {
		return ErrCustomRule
	}
	if !slices.Contains([]string{"ip", "ip_list", "country", "asn", "host", "path", "query", "method", "ua", "header", "uri", "uri_full", "cookie"}, x.Field) {
		return ErrCustomRule
	}
	typed := slices.Contains([]string{"ip", "ip_list", "country", "asn"}, x.Field)
	if x.ValueSyntax != "" && x.ValueSyntax != "plain" && x.ValueSyntax != "cloudflare" {
		return ErrCustomLiteral
	}
	if (typed || exists) && x.ValueSyntax == "cloudflare" {
		return ErrCustomLiteral
	}
	if typed && x.Op != "in" || !typed && !exists && !slices.Contains([]string{"equals", "contains", "prefix", "suffix", "regex"}, x.Op) {
		return ErrCustomRule
	}
	if x.Field == "header" {
		if !ValidHeader(x.Header) {
			return ErrCustomRule
		}
	} else if x.Header != "" {
		return ErrCustomRule
	}
	if x.Field == "cookie" {
		if !cookieNameRe.MatchString(x.CookieName) {
			return ErrCustomRule
		}
	} else if x.CookieName != "" {
		return ErrCustomRule
	}
	for _, source := range x.Values {
		v, err := RuleValue(source, x.ValueSyntax, x.Op == "regex")
		if err != nil {
			return err
		}
		if !customValue(v) && !(x.Field == "cookie" && x.Op == "equals" && v == "") {
			return ErrCustomRule
		}
		switch x.Field {
		case "ip":
			if _, e := netip.ParsePrefix(v); e != nil {
				if _, e = netip.ParseAddr(v); e != nil {
					return ErrCustomRule
				}
			}
		case "ip_list":
			if strings.HasPrefix(v, "country:") && !ValidCountryCode(strings.TrimPrefix(v, "country:")) {
				return ErrCustomRule
			}
			if strings.HasPrefix(v, "idc:") {
				n, e := strconv.ParseUint(strings.TrimPrefix(v, "idc:"), 10, 32)
				if e != nil || n == 0 {
					return ErrCustomRule
				}
			}
		case "country":
			if !ValidCountryCode(v) {
				return ErrCustomRule
			}
		case "asn":
			a, e := strconv.ParseUint(v, 10, 32)
			if e != nil || a == 0 {
				return ErrCustomRule
			}
		}
		if x.Op == "regex" {
			if _, e := regexp.Compile(v); e != nil || !boundedCustomRegex(v) {
				return ErrCustomRule
			}
		}
	}
	return nil
}

type customLiteral struct {
	ACL, Known string
	Negative   bool
}

// DNF compilation has a fixed expansion cap, preventing exponential config growth.
func customDNF(x HTTPExpression, neg bool, leaf func(HTTPExpression) (customLiteral, error)) ([][]customLiteral, error) {
	if x.Negate {
		neg = !neg
		x.Negate = false
	}
	if expanded, ok := expandIPSourceExpression(x); ok {
		return customDNF(expanded, neg, leaf)
	}
	if x.Not != nil {
		return customDNF(*x.Not, !neg, leaf)
	}
	if x.Field != "" {
		l, e := leaf(x)
		l.Negative = neg
		return [][]customLiteral{{l}}, e
	}
	children := x.All
	all := children != nil
	if !all {
		children = x.Any
	}
	if neg {
		all = !all
	}
	out := [][]customLiteral{}
	if all {
		out = [][]customLiteral{{}}
	}
	for _, c := range children {
		next, e := customDNF(c, neg, leaf)
		if e != nil {
			return nil, e
		}
		if !all {
			out = append(out, next...)
		} else {
			joined := [][]customLiteral{}
			for _, a := range out {
				for _, b := range next {
					if len(joined) >= 64 {
						return nil, ErrCustomRule
					}
					joined = append(joined, append(append([]customLiteral{}, a...), b...))
				}
			}
			out = joined
		}
		if len(out) > 64 {
			return nil, ErrCustomRule
		}
	}
	return out, nil
}
func compileCustom(dir string, p HTTPRulePolicy) (customOutput, error) {
	out := customOutput{Files: map[string][]byte{}, Dynamic: map[string]bool{}}
	lines := []string{`    http-request set-var(txn.cr_matches) str(start)`}
	needsFullURI := false
	for _, r := range p.Rules {
		token := r.ID + "v" + strconv.Itoa(r.Revision)
		stem := "cr_" + r.ID
		index := 0
		leaf := func(x HTTPExpression) (customLiteral, error) {
			name := fmt.Sprintf("%s_%d", stem, index)
			if x.Field == "uri_full" {
				needsFullURI = true
			}
			index++
			cookieKnown := ""
			if x.Field == "cookie" {
				escaped := regexp.QuoteMeta(x.CookieName)
				present := name + "_present"
				presentFile := "maps/custom/" + present + ".lst"
				out.Files[presentFile] = linesBytes([]string{"(^|,)" + escaped + "(,|$)"})
				lines = append(lines, fmt.Sprintf("    acl %s req.cook_names -m reg -f %s/%s", present, dir, presentFile))
				if x.Op == "exists" {
					known := name + "_known"
					// Commas are not valid Cookie octets. HAProxy may split such
					// headers differently from an application, so leave them unknown.
					lines = append(lines, fmt.Sprintf("    http-request set-var(txn.%s) bool(true) if { req.cook_names -m found } !{ req.fhdr(Cookie) -m sub , }", known), fmt.Sprintf("    acl %s var(txn.%s) -m bool", known, known))
					return customLiteral{ACL: present, Known: known}, nil
				}
				duplicate := name + "_duplicate"
				duplicateFile := "maps/custom/" + duplicate + ".lst"
				out.Files[duplicateFile] = linesBytes([]string{"(^|,)" + escaped + "(,[^,]*)*," + escaped + "(,|$)"})
				lines = append(lines, fmt.Sprintf("    acl %s req.cook_names -m reg -f %s/%s", duplicate, dir, duplicateFile))
				cookieKnown = name + "_known"
				lines = append(lines, fmt.Sprintf("    http-request set-var(txn.%s) bool(true) if %s !%s !{ req.fhdr(Cookie) -m sub , }", cookieKnown, present, duplicate), fmt.Sprintf("    acl %s var(txn.%s) -m bool", cookieKnown, cookieKnown))
			}
			values := []string{}
			for _, source := range x.Values {
				v, err := RuleValue(source, x.ValueSyntax, x.Op == "regex")
				if err != nil {
					return customLiteral{}, err
				}
				values = append(values, v)
			}
			fetch := ""
			op := ""
			known := ""
			switch x.Field {
			case "ip", "ip_list", "country", "asn":
				fetch, op = "src", "ip"
				var knownIPs []string
				if x.Field == "ip_list" {
					values = nil
					for _, id := range x.Values {
						values = append(values, p.Sources[id]...)
					}
					if len(values) > 0 {
						knownIPs = []string{"0.0.0.0/0", "::/0"}
					}
				} else if x.Field == "country" || x.Field == "asn" {
					values = nil
					if p.Geo != nil {
						values, knownIPs = p.Geo(x.Field, x.Values)
					}
				} else {
					knownIPs = []string{"0.0.0.0/0", "::/0"}
				}
				known = name + "_known"
				path := "maps/custom/" + known + ".lst"
				out.Files[path] = rangeList(knownIPs)
				if x.Field != "ip" {
					out.Dynamic[path] = true
				}
				lines = append(lines, fmt.Sprintf("    acl %s src -m ip -f %s/%s", known, dir, path))
			default:
				fetch = map[string]string{"host": "var(txn.host)", "path": "path", "query": "query", "method": "method", "ua": "req.hdr(user-agent)", "uri": "pathq", "uri_full": "var(txn.cr_full_uri)"}[x.Field]
				if x.Field == "header" {
					fetch = "req.hdr(" + x.Header + ")"
				}
				if x.Field == "cookie" {
					fetch = "req.cook(" + x.CookieName + ")"
				}
				op = map[string]string{"equals": "str", "contains": "sub", "prefix": "beg", "suffix": "end", "regex": "reg"}[x.Op]
				known = name + "_known"
				if x.Field == "cookie" {
					known = cookieKnown
				} else {
					lines = append(lines, fmt.Sprintf("    acl %s %s -m found", known, fetch))
				}
			}
			if x.Field == "cookie" && x.Op == "equals" {
				nonempty := []string{}
				hasEmpty := false
				for _, value := range values {
					if value == "" {
						hasEmpty = true
					} else {
						nonempty = append(nonempty, value)
					}
				}
				values = nonempty
				if hasEmpty {
					lines = append(lines, fmt.Sprintf("    http-request set-var(txn.%s_empty) bool(true) if %s !{ %s -m found }", name, known, fetch), fmt.Sprintf("    acl %s var(txn.%s_empty) -m bool", name, name), fmt.Sprintf("    acl %s %s -m len 0", name, fetch))
				}
				if len(values) == 0 {
					return customLiteral{ACL: name, Known: known}, nil
				}
			}
			// Pattern files ignore leading # and trim leading spaces. A regex
			// wrapper preserves values without interpolating user text into config.
			needsWrapper := false
			for _, value := range values {
				if strings.HasPrefix(value, "#") || strings.HasPrefix(value, " ") {
					needsWrapper = true
				}
			}
			if needsWrapper && op != "ip" {
				if x.Op == "regex" {
					for i, value := range values {
						if strings.HasPrefix(value, "#") || strings.HasPrefix(value, " ") {
							values[i] = "(" + value + ")"
						}
					}
				} else {
					op = "reg"
					for i, value := range values {
						pattern := regexp.QuoteMeta(value)
						switch x.Op {
						case "equals":
							pattern = "^" + pattern + "$"
						case "prefix":
							pattern = "^" + pattern
						case "suffix":
							pattern = "(" + pattern + ")$"
						default:
							pattern = "(" + pattern + ")"
						}
						values[i] = pattern
					}
				}
			}
			path := "maps/custom/" + name + ".lst"
			out.Files[path] = linesBytes(values)
			if x.Field == "ip_list" || x.Field == "country" || x.Field == "asn" {
				out.Dynamic[path] = true
			}
			ci := ""
			if op != "ip" && (x.IgnoreCase || x.Field == "host") {
				ci = " -i"
			}
			lines = append(lines, fmt.Sprintf("    acl %s %s -m %s%s -f %s/%s", name, fetch, op, ci, dir, path))
			return customLiteral{ACL: name, Known: known}, nil
		}
		clauses, e := customDNF(r.When, false, leaf)
		if e != nil {
			return out, e
		}
		if len(r.Sites) > 0 {
			path := "maps/custom/" + stem + "_sites.lst"
			out.Files[path] = linesBytes(r.Sites)
			lines = append(lines, fmt.Sprintf("    acl %s_site var(txn.security_site) -m str -f %s/%s", stem, dir, path))
		}
		for _, clause := range clauses {
			terms := []string{"!blocked", "!ip_allow", "!web_allow", "!list_pass", "!acme", "!{ var(txn.cr_done) -m bool }", "{ var(txn.security_site) -m found }"}
			if len(r.Sites) > 0 {
				terms = append(terms, stem+"_site")
			}
			if r.ExpiresAt > 0 {
				terms = append(terms, fmt.Sprintf("{ date lt %d }", r.ExpiresAt))
			}
			for _, l := range clause {
				terms = append(terms, l.Known)
				a := l.ACL
				if l.Negative {
					a = "!" + a
				}
				terms = append(terms, a)
			}
			lines = append(lines, "    http-request set-var(txn."+stem+") bool(true) if "+strings.Join(terms, " "))
		}
		hit := "{ var(txn." + stem + ") -m bool }"
		action := r.Action
		if r.Mode == "observe" {
			action = "log"
		}
		// Website-wide observation also suppresses custom actions.
		if action != "log" {
			lines = append(lines, fmt.Sprintf("    http-request set-var-fmt(txn.cr_matches) \"%%[var(txn.cr_matches)],%s:log\" if %s { var(txn.prot) -m sub ,observe, }", token, hit))
			hit += " !{ var(txn.prot) -m sub ,observe, }"
		}
		lines = append(lines, fmt.Sprintf("    http-request set-var-fmt(txn.cr_matches) \"%%[var(txn.cr_matches)],%s:%s\" if %s", token, action, hit))
		switch action {
		case "block":
			lines = append(lines, fmt.Sprintf("    http-request set-var(txn.block) str(%d:custom-%s) if %s", r.Status, token, hit), "    http-request set-var(txn.enforced_block) var(txn.block) if "+hit, "    http-request set-header X-Lmcwhm-Custom "+token+" if "+hit)
		case "redirect":
			lines = append(lines, "    http-request set-header X-Lmcwhm-Custom redirect-"+token+" if "+hit)
		case "pass":
			for _, v := range []string{"dedicated", "crawler", "idc", "cc", "waf"} {
				lines = append(lines, "    http-request set-var(txn.cr_skip_"+v+") bool(true) if "+hit)
			}
		case "skip":
			for _, v := range r.Skip {
				if v == "custom" {
					lines = append(lines, "    http-request set-var(txn.cr_done) bool(true) if "+hit)
				} else {
					lines = append(lines, "    http-request set-var(txn.cr_skip_"+v+") bool(true) if "+hit)
				}
			}
		}
		if action == "pass" || action == "block" || action == "redirect" {
			lines = append(lines, "    http-request set-var(txn.cr_done) bool(true) if "+hit)
		}
		if action == "redirect" {
			for _, v := range []string{"dedicated", "crawler", "idc", "cc", "waf"} {
				lines = append(lines, "    http-request set-var(txn.cr_skip_"+v+") bool(true) if "+hit)
			}
		}
		if action == "block" || action == "redirect" {
			page := ""
			if r.PageID > 0 {
				page = "p" + strconv.FormatInt(r.PageID, 10)
			}
			out.Responses = append(out.Responses, CustomResponse{Token: token, Action: action, Target: r.Redirect, Status: r.Status, Page: page})
		}
	}
	lines = append(lines, "    http-request set-header X-Lmcwhm-Pass 1 if { var(txn.cr_skip_waf) -m bool }", "    http-request set-header X-Lmcwhm-Custom-Matches %[var(txn.cr_matches)] if { var(txn.cr_matches) -m found }")
	if needsFullURI {
		lines = append(customFullURIPreamble(), lines...)
	}
	out.Config = strings.Join(lines, "\n")
	return out, nil
}
func linesBytes(v []string) []byte { return []byte(strings.Join(v, "\n") + "\n") }

// SetCustomRuleLists refreshes complete per-condition ACLs after a source list changes.
func (e *Env) SetCustomRuleLists(ctx context.Context) error {
	if e.CustomRules == nil {
		return nil
	}
	p, err := e.CustomRules()
	if err != nil {
		return err
	}
	out, err := compileCustom(e.EdgeDir(), p)
	if err != nil {
		return err
	}
	listsMu.Lock()
	defer listsMu.Unlock()
	// Disable availability first: neither positive nor negative conditions may
	// observe a partially refreshed source. Restore availability only after all ACLs succeed.
	for name := range out.Files {
		if out.Dynamic[name] && strings.HasSuffix(name, "_known.lst") {
			if err := e.pushCustomList(ctx, filepath.Join(e.EdgeDir(), name), nil); err != nil {
				return err
			}
		}
	}
	for name, body := range out.Files {
		if out.Dynamic[name] && !strings.HasSuffix(name, "_known.lst") {
			if err := e.pushCustomList(ctx, filepath.Join(e.EdgeDir(), name), body); err != nil {
				return err
			}
		}
	}
	for name, body := range out.Files {
		if out.Dynamic[name] && strings.HasSuffix(name, "_known.lst") {
			if err := e.pushCustomList(ctx, filepath.Join(e.EdgeDir(), name), body); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Env) customPolicy() (HTTPRulePolicy, error) {
	if e.CustomRules == nil {
		return HTTPRulePolicy{}, nil
	}
	return e.CustomRules()
}
func (e *Env) customResponses() ([]CustomResponse, error) {
	p, err := e.customPolicy()
	if err != nil {
		return nil, err
	}
	// nginx needs all configured response variants, even when a rule is disabled or observing.
	var out []CustomResponse
	for _, r := range p.Rules {
		if r.Action != "block" && r.Action != "redirect" {
			continue
		}
		page := ""
		if r.PageID > 0 {
			page = "p" + strconv.FormatInt(r.PageID, 10)
		}
		out = append(out, CustomResponse{Token: r.ID + "v" + strconv.Itoa(r.Revision), Action: r.Action, Target: r.Redirect, Status: r.Status, Page: page})
	}
	return out, nil
}
func customNginx(responses []CustomResponse) string {
	var s strings.Builder
	s.WriteString("    # Only trusted edge decisions select a per-rule response. Internal redirects finish normally.\n    if ($uri ~ ^/__lmcwhm_rule/) { break; }\n")
	for _, r := range responses {
		if r.Action == "redirect" {
			fmt.Fprintf(&s, "    if ($http_x_lmcwhm_custom = %s) { return %d \"%s\"; }\n", "redirect-"+r.Token, r.Status, r.Target)
			continue
		}
		if r.Page == "" || r.Status == 444 {
			continue
		}
		fmt.Fprintf(&s, "    if ($http_x_lmcwhm_custom = %s) { rewrite ^ /__lmcwhm_rule/%s last; }\n    location = /__lmcwhm_rule/%s {\n        internal;\n        error_page %d =%d /__lmcwhm_err/%s.html;\n        return %d;\n    }\n", r.Token, r.Token, r.Token, r.Status, r.Status, r.Page, r.Status)
	}
	s.WriteString("    # Fail closed while an older edge worker carries a redirect revision no longer known here.\n    if ($http_x_lmcwhm_custom ~ ^redirect-) { return 503; }\n")
	return s.String()
}

func (e *Env) pushCustomList(ctx context.Context, path string, body []byte) error {
	if _, err := os.Stat(e.adminSock()); err == nil {
		values := strings.Fields(string(body))
		if err = e.pushList(ctx, path, values); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeIfChanged(path, body)
}

func CheckHTTPRulePolicy(p HTTPRulePolicy) error {
	_, err := compileCustom("/custom-preview", p)
	return err
}

// HAProxy uses PCRE: exclude nested / ambiguous repeated groups even though RE2 accepts them.
func boundedCustomRegex(v string) bool {
	if len(v) > 256 {
		return false
	}
	tree, err := syntax.Parse(v, syntax.Perl)
	if err != nil {
		return false
	}
	var check func(*syntax.Regexp, bool) bool
	check = func(r *syntax.Regexp, repeated bool) bool {
		repeat := r.Op == syntax.OpStar || r.Op == syntax.OpPlus || r.Op == syntax.OpQuest || r.Op == syntax.OpRepeat
		if repeated && (repeat || r.Op == syntax.OpAlternate) {
			return false
		}
		if r.Op == syntax.OpRepeat && r.Max > 1000 {
			return false
		}
		for _, child := range r.Sub {
			if !check(child, repeated || repeat) {
				return false
			}
		}
		return true
	}
	return check(tree, false)
}

// Geo-backed list choices remain typed leaves, so NOT keeps each field's known-data guard.
func expandIPSourceExpression(x HTTPExpression) (HTTPExpression, bool) {
	if x.Field != "ip_list" {
		return x, false
	}
	var countries, asns, lists []string
	for _, id := range x.Values {
		switch {
		case strings.HasPrefix(id, "country:"):
			countries = append(countries, strings.TrimPrefix(id, "country:"))
		case strings.HasPrefix(id, "idc:"):
			asns = append(asns, strings.TrimPrefix(id, "idc:"))
		default:
			lists = append(lists, id)
		}
	}
	if len(countries) == 0 && len(asns) == 0 {
		return x, false
	}
	parts := []HTTPExpression{}
	if len(lists) > 0 {
		parts = append(parts, HTTPExpression{Field: "ip_list", Op: "in", Values: lists})
	}
	if len(countries) > 0 {
		parts = append(parts, HTTPExpression{Field: "country", Op: "in", Values: countries})
	}
	if len(asns) > 0 {
		parts = append(parts, HTTPExpression{Field: "asn", Op: "in", Values: asns})
	}
	if len(parts) == 1 {
		return parts[0], true
	}
	return HTTPExpression{Any: parts}, true
}

// Derive the public scheme only from TLS or a single header from a trusted proxy.
// Run before the frontends overwrite their origin-facing X-Forwarded-Proto value.
func customFullURIPreamble() []string {
	return []string{
		`    http-request set-var(txn.cr_scheme) str(http) if !cdn_peer !{ ssl_fc }`,
		`    http-request set-var(txn.cr_scheme) str(https) if !cdn_peer { ssl_fc }`,
		`    http-request set-var(txn.cr_scheme) str(http) if { var(txn.local_direct) -m bool } !{ ssl_fc }`,
		`    http-request set-var(txn.cr_scheme) str(https) if { var(txn.local_direct) -m bool } { ssl_fc }`,
		`    http-request set-var(txn.cr_scheme) req.fhdr(X-Forwarded-Proto),lower if cdn_peer { req.fhdr_cnt(X-Forwarded-Proto) eq 1 } { req.hdr_cnt(X-Forwarded-Proto) eq 1 } { req.fhdr(X-Forwarded-Proto),lower -m str http https }`,
		`    http-request set-var-fmt(txn.cr_full_uri) "%[var(txn.cr_scheme)]://%[req.fhdr(host),lower]%[pathq]" if { var(txn.cr_scheme) -m found } { req.fhdr_cnt(host) eq 1 } { pathq -m found }`,
	}
}
