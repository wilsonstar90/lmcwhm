package secevents

import (
	"fmt"
	"github.com/wilsonstar90/lmcwhm/internal/logcenter"
	"testing"
	"time"
)

func TestCustomRuleMatchLog(t *testing.T) {
	line := fmt.Sprintf(`203.0.113.1 - - [%s] "GET /one HTTP/1.1" 403 100 "-" "Browser" "a.test" "custom-blockv2" "-" "0.001" "-" "rid=abc-123" "cr=start,logv1:log,skipv1:skip,blockv2:block,"`, time.Now().Format("02/Jan/2006:15:04:05 -0700"))
	a := logcenter.ParseAccess(line)
	events := CustomRuleEvents(a, "a.test")
	if len(events) != 3 {
		t.Fatalf("matches lost: %+v access=%+v", events, a)
	}
	if events[0].Action != "detected" || events[1].Action != "skipped" || events[2].Action != "blocked" {
		t.Fatal(events)
	}
	if banEligible(events[0]) || banEligible(events[1]) {
		t.Fatal("non-blocking custom match became ban evidence")
	}
	if events[2].Rule != "blockv2" || events[2].RequestID != "abc-123" {
		t.Fatal(events[2])
	}
	a.CustomMatches = "start,passv1:pass,gov1:redirect,"
	for _, event := range CustomRuleEvents(a, "a.test") {
		if banEligible(event) {
			t.Fatal("pass/redirect is ban evidence", event)
		}
	}
}
