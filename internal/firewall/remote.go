package firewall

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/cfdns"
	"github.com/wilsonstar90/lmcwhm/internal/linode"
)

// SyncReport is the result of pushing the manual lists outwards.
type CloudTarget struct {
	Provider  string `json:"provider"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Desired   string `json:"desired_hash"`
	Actual    string `json:"actual_hash,omitempty"`
	CheckedAt int64  `json:"checked_at"`
	Error     string `json:"error,omitempty"`
}
type SyncReport struct {
	ReadOnly bool          `json:"read_only"`
	Targets  []CloudTarget `json:"targets"`
	Coverage string        `json:"coverage"`

	Verified   bool     `json:"verified"`
	At         int64    `json:"at"`
	Cloudflare []string `json:"cloudflare,omitempty"` // per-zone results
	Linode     string   `json:"linode,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

var (
	reportMu   sync.Mutex
	lastReport SyncReport
)

func LastSync() SyncReport {
	reportMu.Lock()
	defer reportMu.Unlock()
	return lastReport
}

// SyncRemote pushes active manual block and allow entries to
// every Cloudflare zone the token can see (when CFSync) and to the chosen
// Linode Cloud Firewall (when LinodeSync / LinodePorts). Bans from CrowdSec,
// legacy automatic MCP sources and public lists stay local: they churn too fast for the
// APIs' rate limits.
func (sv *Service) SyncRemote(ctx context.Context, cfToken string) SyncReport {
	return sv.remotePolicy(ctx, cfToken, true)
}
func (sv *Service) VerifyRemote(ctx context.Context, cfToken string) SyncReport {
	return sv.remotePolicy(ctx, cfToken, false)
}
func (sv *Service) remotePolicy(ctx context.Context, cfToken string, write bool) (rep SyncReport) {
	sv.remoteMu.Lock()
	defer sv.remoteMu.Unlock()
	rep = SyncReport{At: time.Now().Unix(), ReadOnly: !write, Targets: []CloudTarget{}, Coverage: "managed rules only; HTTP entry ports defer to application; other cloud rules and Bot Fight Mode may still reject requests"}
	revision := sv.Revision("cloud")
	attempted := false
	defer func() {
		var err error
		if len(rep.Errors) > 0 {
			err = errors.New(strings.Join(rep.Errors, "; "))
		}
		sv.RecordApply("cloud", revision, attempted, err)
	}()
	defer func() {
		reportMu.Lock()
		lastReport = rep
		reportMu.Unlock()
	}()
	c, err := sv.Config(ctx)
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}
	blocks, err := sv.ManualIPs(ctx, "block")
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}
	allows, err := sv.ManualIPs(ctx, "allow")
	if err != nil {
		rep.Errors = append(rep.Errors, err.Error())
		return rep
	}
	if c.CFSync && cfToken == "" {
		rep.Errors = append(rep.Errors, "cloudflare: missing credentials")
	}
	if (c.LinodeSync || c.LinodePorts) && (c.LinodeToken == "" || c.LinodeFirewall <= 0) {
		rep.Errors = append(rep.Errors, "linode: missing target or credentials")
	}
	if c.CFSync && cfToken != "" {
		attempted = true
		cf := cfdns.New(cfToken)
		zones, err := cf.Zones(ctx)
		if err != nil {
			rep.Errors = append(rep.Errors, err.Error()) // already "cloudflare: …"
		}
		if err == nil && len(zones) == 0 {
			rep.Errors = append(rep.Errors, "cloudflare: no visible target zones")
		}
		patterns, patternErr := sv.Patterns(ctx, "ua", "allow")
		var uas []cfdns.UAPattern
		for _, p := range patterns {
			if p.Enabled {
				uas = append(uas, cfdns.UAPattern{Match: p.Match, Value: p.Value})
			}
		}
		want, compileErr := cfdns.CompileUnifiedPolicy(blocks, allows, uas)
		for _, z := range zones {
			target := CloudTarget{Provider: "cloudflare", Name: z.Name, State: "applied", Desired: cfdns.PolicyHash(want), CheckedAt: time.Now().Unix()}
			err := patternErr
			if err == nil {
				err = compileErr
			}
			if err == nil {
				if write {
					err = cf.SyncUnifiedPolicy(ctx, z.ID, want)
				} else {
					err = cf.VerifyUnifiedPolicy(ctx, z.ID, want)
					if err == nil {
						err = cf.VerifyAccess(ctx, z.ID, nil, nil)
					}
				}
			}
			actual, readErr := cf.UnifiedRules(ctx, z.ID)
			if readErr == nil {
				target.Actual = cfdns.PolicyHash(actual.Rules[:min(len(want), len(actual.Rules))])
			} else if err == nil {
				err = readErr
			}
			if err != nil {
				target.State = "error"
				target.Error = err.Error()
				rep.Errors = append(rep.Errors, z.Name+": "+err.Error())
			} else {
				rep.Cloudflare = append(rep.Cloudflare, z.Name+": conditional IP/UA policy verified")
			}
			rep.Targets = append(rep.Targets, target)
		}
	}
	if (c.LinodeSync || c.LinodePorts) && c.LinodeToken != "" && c.LinodeFirewall > 0 {
		attempted = true
		startErrors := len(rep.Errors)
		target := CloudTarget{Provider: "linode", Name: strconv.Itoa(c.LinodeFirewall), State: "applied", CheckedAt: time.Now().Unix()}
		defer func() {
			if len(rep.Errors) > startErrors {
				target.State = "error"
				target.Error = strings.Join(rep.Errors[startErrors:], "; ")
			}
			rep.Targets = append(rep.Targets, target)
		}()
		cl := linode.New(c.LinodeToken)
		rules, err := cl.Rules(ctx, c.LinodeFirewall)
		if err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			return rep
		}
		var lb, la []string
		if c.LinodeSync {
			lb, la = blocks, allows
		}
		ports := ""
		if c.LinodePorts {
			ports = strings.ReplaceAll(joinInts(sv.ProtectedPorts(ctx)), " ", "")
		}
		next, overflow, err := linode.ApplyManagedHTTP(rules, lb, la, ports, strings.ReplaceAll(joinInts(sv.HTTPPorts()), " ", ""))
		if err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			return rep
		}
		target.Desired = linode.PolicyHash(next)
		if write {
			if err := cl.PutRules(ctx, c.LinodeFirewall, next); err != nil {
				rep.Errors = append(rep.Errors, err.Error())
				return rep
			}
		}
		actual, err := cl.Rules(ctx, c.LinodeFirewall)
		if err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			return rep
		}
		target.Actual = linode.PolicyHash(actual)
		if !linode.ManagedEqual(actual, next) {
			rep.Errors = append(rep.Errors, "linode: read-back policy mismatch")
			return rep
		}
		rep.Linode = "blocked " + strconv.Itoa(min(len(lb), linode.MaxAddresses)) + ", allowed " + strconv.Itoa(min(len(la), linode.MaxAddresses))
		if len(overflow) > 0 {
			rep.Linode += ", " + strconv.Itoa(len(overflow)) + " over Linode's per-rule limit (kept on the server only)"
		}
	}
	rep.Verified = attempted && len(rep.Errors) == 0
	return rep
}
