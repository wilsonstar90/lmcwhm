package webenv

import (
	"fmt"
	"strings"

	"github.com/wilsonstar90/lmcwhm/internal/netinfo"
)

// proxyHeader resolves a configured header only after the caller authenticates
// the socket peer. XFF walks right-to-left over configured proxies (at most MaxProxyHops
// hops); attacker-supplied values to the left of the first untrusted hop are ignored.
func proxyHeader(header, dest, condition, dir string) string {
	var b strings.Builder
	if !strings.EqualFold(header, "X-Forwarded-For") {
		fmt.Fprintf(&b, "    http-request set-var(%s) req.hdr_ip(%s,-1) if %s !{ var(%s) -m found } { req.fhdr_cnt(%s) eq 1 } { req.hdr_cnt(%s) eq 1 }\n", dest, header, condition, dest, header, header)
		return b.String()
	}
	fmt.Fprintf(&b, "    http-request unset-var(txn.walk)\n    http-request set-var(txn.walk) req.hdr_ip(%s,-1) if %s !{ var(%s) -m found } { req.fhdr_cnt(%s) eq 1 } { req.hdr_cnt(%s) le %d }\n", header, condition, dest, header, header, netinfo.MaxProxyHops)
	// One ACL name with multiple definitions is an OR, covering both provider and
	// explicitly configured proxy networks. The caller declares it once per guard.
	for hop := 2; hop <= netinfo.MaxProxyHops; hop++ {
		b.WriteString("    http-request unset-var(txn.walking)\n    http-request set-var(txn.walking) bool(true) if chain_proxy\n    http-request unset-var(txn.next_ip)\n")
		fmt.Fprintf(&b, "    http-request set-var(txn.next_ip) req.hdr_ip(%s,-%d) if { var(txn.walking) -m bool }\n", header, hop)
		b.WriteString("    http-request unset-var(txn.walk) if { var(txn.walking) -m bool }\n    http-request set-var(txn.walk) var(txn.next_ip) if { var(txn.walking) -m bool } { var(txn.next_ip) -m found }\n")
	}
	fmt.Fprintf(&b, "    http-request set-var(%s) var(txn.walk) if %s !{ var(%s) -m found } { var(txn.walk) -m found } !chain_proxy\n", dest, condition, dest)
	return b.String()
}
