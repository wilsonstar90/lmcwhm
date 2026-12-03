package firewall

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"
)

var ErrPolicy = errors.New("fw.invalid_policy")

type Exemption struct {
	ID        int64  `json:"id"`
	IP        string `json:"ip"`
	Scope     string `json:"scope"` // autoban | web | waf; never opens a port
	Remark    string `json:"remark"`
	ExpiresAt int64  `json:"expires_at"`
}

func (sv *Service) Exemptions(ctx context.Context) ([]Exemption, error) {
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id,ip,scope,remark,expires_at FROM fw_exemptions WHERE expires_at=0 OR expires_at>? ORDER BY id DESC`, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Exemption{}
	for rows.Next() {
		var x Exemption
		if err := rows.Scan(&x.ID, &x.IP, &x.Scope, &x.Remark, &x.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (sv *Service) SaveExemption(ctx context.Context, x Exemption) (Exemption, error) {
	_, ip, err := NormIP(x.IP)
	if err != nil {
		return x, err
	}
	x.IP = ip
	if (x.Scope != "autoban" && x.Scope != "web" && x.Scope != "waf") || len(x.Remark) > 500 || x.ExpiresAt < 0 || x.ExpiresAt > 0 && x.ExpiresAt <= time.Now().Unix() {
		return x, ErrPolicy
	}
	err = sv.st.DB.QueryRowContext(ctx, `INSERT INTO fw_exemptions(ip,scope,remark,expires_at,created_at) VALUES(?,?,?,?,?) ON CONFLICT(ip,scope) DO UPDATE SET remark=excluded.remark,expires_at=excluded.expires_at RETURNING id`, x.IP, x.Scope, x.Remark, x.ExpiresAt, time.Now().Unix()).Scan(&x.ID)
	if err == nil {
		sv.listsChanged()
	}
	return x, err
}
func (sv *Service) DeleteExemption(ctx context.Context, id int64) error {
	res, err := sv.st.DB.ExecContext(ctx, `DELETE FROM fw_exemptions WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	sv.listsChanged()
	return nil
}
func (sv *Service) Exempt(ctx context.Context, ip, scope string) bool {
	if sv.Allowed(ctx, ip) {
		return true
	}
	p, _, err := NormIP(ip)
	if err != nil {
		return false
	}
	xs, err := sv.Exemptions(ctx)
	if err != nil {
		return false
	}
	for _, x := range xs {
		if x.Scope == scope {
			q, _, err := NormIP(x.IP)
			if err == nil && covers(q, p) {
				return true
			}
		}
	}
	return false
}

type AutoDecision struct {
	ID        int64  `json:"id"`
	IP        string `json:"ip"`
	Site      string `json:"site"`
	Scope     string `json:"scope"`
	Mode      string `json:"mode"`
	Source    string `json:"source"`
	Reason    string `json:"reason"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

func (sv *Service) AutoDecisions(ctx context.Context) ([]AutoDecision, error) {
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id,ip,site,scope,mode,source,reason,created_at,expires_at FROM fw_auto_decisions WHERE expires_at>? ORDER BY id DESC`, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutoDecision{}
	for rows.Next() {
		var x AutoDecision
		if err := rows.Scan(&x.ID, &x.IP, &x.Site, &x.Scope, &x.Mode, &x.Source, &x.Reason, &x.CreatedAt, &x.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (sv *Service) Decide(ctx context.Context, site, ip string, ttl time.Duration, reason, source, scope, mode string) error {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Zone() != "" || ttl <= 0 || (scope != "site" && scope != "global") || (mode != "observe" && mode != "enforce") {
		return ErrPolicy
	}
	ip = a.Unmap().String()
	if scope == "site" {
		if site == "" || strings.ContainsAny(site, " \r\n\t|/") {
			return ErrPolicy
		}
		var n int
		if err := sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sites WHERE domain=? AND passthrough=0`, site).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrPolicy
		}
	} else {
		site = ""
	}
	exemptions, err := sv.Exemptions(ctx)
	if err != nil {
		return err
	}
	for _, x := range exemptions {
		p, _, err := NormIP(x.IP)
		if x.Scope == "autoban" && err == nil && p.Contains(a.Unmap()) {
			return ErrAllowed
		}
	}
	if sv.Allowed(ctx, ip) || sv.Trusted(ctx, ip) || coveredBy(netip.PrefixFrom(a, a.BitLen()), sv.self()) {
		return ErrAllowed
	}
	if mode == "enforce" && scope == "global" {
		var err error
		if source == "waf" {
			_, err = sv.AddWAFBan(ctx, ip, ttl, reason)
		} else {
			_, err = sv.AddIP(ctx, ip, "block", ttl, "autoban", reason)
		}
		if errors.Is(err, ErrAlreadyBlocked) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	now := time.Now().Unix()
	tx, err := sv.st.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	novel := scope == "site" && mode == "enforce" && sv.newWAFBlock(ctx, tx, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()), source == "waf")
	res, err := tx.ExecContext(ctx, `INSERT INTO fw_auto_decisions(ip,site,scope,mode,source,reason,created_at,expires_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(ip,site,scope,mode) DO UPDATE SET source=excluded.source,reason=excluded.reason,created_at=excluded.created_at,expires_at=excluded.expires_at,released=0 WHERE fw_auto_decisions.expires_at<=?`, ip, site, scope, mode, source, reason, now, now+int64(ttl.Seconds()), now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, err = sv.st.DB.ExecContext(ctx, `INSERT INTO fw_decision_history(decision_id,ip,site,event,detail,created_at) SELECT id,ip,site,'matched',?,? FROM fw_auto_decisions WHERE ip=? AND site=? AND scope=? AND mode=?`, reason, now, ip, site, scope, mode)
		if err != nil {
			return err
		}
	}
	if n, _ := res.RowsAffected(); n > 0 {
		sv.listsChanged()
		if novel {
			sv.OnWAFBlock(ctx, IP{IP: ip, List: "block", Source: "autoban", Scope: "site", Site: site, Remark: reason, CreatedAt: now, ExpiresAt: now + int64(ttl.Seconds())})
		}
	}
	return nil
}
func (sv *Service) DeleteDecision(ctx context.Context, id int64) error {
	var ip, scope, mode string
	if err := sv.st.DB.QueryRowContext(ctx, `SELECT ip,scope,mode FROM fw_auto_decisions WHERE id=?`, id).Scan(&ip, &scope, &mode); err != nil {
		return ErrNotFound
	}
	if scope == "global" && mode == "enforce" {
		if err := sv.SyncBans(ctx, "autoban", nil, []string{ip}); err != nil {
			return err
		}
	}
	_, err := sv.st.DB.ExecContext(ctx, `DELETE FROM fw_auto_decisions WHERE id=?`, id)
	if err == nil {
		sv.listsChanged()
	}
	return err
}

func (sv *Service) SiteBanMap(ctx context.Context) (map[string]string, error) {
	xs, err := sv.AutoDecisions(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, x := range xs {
		if x.Scope == "site" && x.Mode == "enforce" {
			out[x.IP+"|"+x.Site] = "1"
		}
	}
	return out, nil
}

// DecisionPage includes recently expired decisions for rollout review.
func (sv *Service) DecisionPage(ctx context.Context, limit, offset int, ips ...string) ([]AutoDecision, int, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := ""
	args := []any{}
	if len(ips) > 0 && ips[0] != "" {
		where = " WHERE ip=?"
		args = append(args, ips[0])
	}
	var total int
	if err := sv.st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM fw_auto_decisions`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id,ip,site,scope,mode,source,reason,created_at,expires_at FROM fw_auto_decisions`+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AutoDecision{}
	for rows.Next() {
		var x AutoDecision
		if err := rows.Scan(&x.ID, &x.IP, &x.Site, &x.Scope, &x.Mode, &x.Source, &x.Reason, &x.CreatedAt, &x.ExpiresAt); err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}
func (sv *Service) expirePolicy(ctx context.Context, now int64) {
	changed := false
	for _, query := range []string{`DELETE FROM fw_exemptions WHERE expires_at>0 AND expires_at<=?`, `UPDATE fw_auto_decisions SET released=1 WHERE released=0 AND expires_at<=?`} {
		res, err := sv.st.DB.ExecContext(ctx, query, now)
		if err != nil {
			sv.logf("firewall policy expiry", "err", err)
			continue
		}
		n, _ := res.RowsAffected()
		changed = changed || n > 0
	}
	sv.st.DB.ExecContext(ctx, `DELETE FROM fw_auto_decisions WHERE expires_at<?`, now-30*86400)
	sv.st.DB.ExecContext(ctx, `DELETE FROM fw_decision_history WHERE created_at<?`, now-90*86400)
	if changed {
		sv.listsChanged()
	}
}

type DecisionHistory struct {
	ID         int64  `json:"id"`
	DecisionID int64  `json:"decision_id"`
	IP         string `json:"ip"`
	Site       string `json:"site"`
	Event      string `json:"event"`
	Detail     string `json:"detail"`
	CreatedAt  int64  `json:"created_at"`
}

func (sv *Service) History(ctx context.Context, ip string, offset int) ([]DecisionHistory, error) {
	rows, err := sv.st.DB.QueryContext(ctx, `SELECT id,decision_id,ip,site,event,detail,created_at FROM fw_decision_history WHERE (?='' OR ip=?) ORDER BY id DESC LIMIT 50 OFFSET ?`, ip, ip, max(0, offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecisionHistory{}
	for rows.Next() {
		var x DecisionHistory
		if err = rows.Scan(&x.ID, &x.DecisionID, &x.IP, &x.Site, &x.Event, &x.Detail, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
