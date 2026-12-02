package firewall

import (
	"context"
	"strings"
	"time"
)

// IPFilter includes manual, feed, crawler trust, community and automatic entries.
type IPFilter struct {
	List           string
	Source         string
	Query          string
	Offset         int
	Limit          int
	IncludeExpired bool
}
type IPPage struct {
	Items   []IP `json:"items"`
	Total   int  `json:"total"`
	Offset  int  `json:"offset"`
	Limit   int  `json:"limit"`
	HasMore bool `json:"has_more"`
}

func (sv *Service) QueryIPs(ctx context.Context, f IPFilter) (IPPage, error) {
	out := IPPage{Items: []IP{}, Offset: max(f.Offset, 0), Limit: f.Limit}
	if out.Limit <= 0 || out.Limit > 500 {
		out.Limit = 100
	}
	where := "1=1"
	args := []any{}
	if !f.IncludeExpired {
		where += " AND (expires_at=0 OR expires_at>?)"
		args = append(args, time.Now().Unix())
	}
	if f.List != "" {
		where += " AND list=?"
		args = append(args, f.List)
	}
	if f.Source == "feed" {
		where += " AND source LIKE 'feed:%'"
	} else if f.Source != "" {
		where += " AND source=?"
		args = append(args, f.Source)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where += " AND (ip LIKE ? OR remark LIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if err := sv.st.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM fw_ips WHERE "+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := sv.st.DB.QueryContext(ctx, "SELECT id,ip,list,source,remark,expires_at,created_at FROM fw_ips WHERE "+where+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, out.Limit, out.Offset)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var x IP
		if err := rows.Scan(&x.ID, &x.IP, &x.List, &x.Source, &x.Remark, &x.ExpiresAt, &x.CreatedAt); err != nil {
			return out, err
		}
		out.Items = append(out.Items, x)
	}
	out.HasMore = out.Offset+len(out.Items) < out.Total
	return out, rows.Err()
}
