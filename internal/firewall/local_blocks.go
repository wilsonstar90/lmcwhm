package firewall

import (
	"context"
	"database/sql"
	"net/netip"
	"strings"
	"time"
)

// newWAFBlock checks the pre-write state inside the same transaction as the
// insertion. Exact matches and covering CIDRs (including feed/community entries)
// suppress notifications; expired blocks do not. A lookup failure never claims
// the address was absent and never prevents the firewall write itself.
func (sv *Service) newWAFBlock(ctx context.Context, tx *sql.Tx, p netip.Prefix, waf bool) bool {
	if sv.OnWAFBlock == nil || !waf {
		return false
	}
	covered, err := coveringBlock(ctx, tx, p)
	if err != nil {
		sv.logf("firewall alert lookup", "err", err)
		return false
	}
	return !covered
}

func coveringBlock(ctx context.Context, tx *sql.Tx, p netip.Prefix) (bool, error) {
	args := []any{}
	if p.IsSingleIP() {
		args = append(args, p.Addr().String())
	}
	for bits := 0; bits <= p.Bits(); bits++ {
		args = append(args, netip.PrefixFrom(p.Addr(), bits).Masked().String())
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")
	args = append(args, time.Now().Unix())
	var covered bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM fw_ips WHERE list='block' AND ip IN (`+marks+`) AND (expires_at=0 OR expires_at>?))`, args...).Scan(&covered)
	return covered, err
}
