package server

import (
	"context"
	"fmt"
	"time"

	"github.com/wilsonstar90/lmcwhm/internal/alert"
	"github.com/wilsonstar90/lmcwhm/internal/firewall"
)

func (s *Server) wafBlockAlert(ctx context.Context, ip firewall.IP) {
	expiry := "permanent"
	if ip.ExpiresAt > 0 {
		expiry = time.Unix(ip.ExpiresAt, 0).UTC().Format(time.RFC3339)
	}
	body := fmt.Sprintf("Trigger: WAF auto-ban\nIP/range: %s\nSource: %s\nReason: %s\nExpires: %s\nNo active configured block entry covered this address/range before WAF auto-ban added it locally. This checks the panel's current data, not every public blacklist.", ip.IP, ip.Source, ip.Remark, expiry)
	s.Alerts.Emit(ctx, alert.KindFirewallDrop, ip.IP, "warning", "New WAF firewall block: "+ip.IP, body, false)
}
