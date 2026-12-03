package site

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestStopSettingsPersistenceAndIsolation(t *testing.T) {
	sv := newTestSvc(t)
	ctx := context.Background()
	sites := []Site{{Domain: "a.test", Type: "static", Target: TargetSite, Root: "/www/a", Stopped: true}, {Domain: "b.test", Type: "static", Target: TargetSite, Root: "/www/b", Stopped: true}}
	for i := range sites {
		html := "<h1>" + sites[i].Domain + "</h1>"
		mode := "custom"
		ips := []string{"203.0.113.7/32", "::ffff:203.0.113.7", "2001:db8:1::9/64"}
		if err := applySettings(&sites[i], UpdateInput{StopMode: &mode, StopHTML: &html, StopAllowIPs: &ips}); err != nil {
			t.Fatal(err)
		}
		if err := sv.save(ctx, &sites[i]); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range sites {
		got, err := sv.Get(ctx, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.StopMode != "custom" || got.StopHTML != "<h1>"+s.Domain+"</h1>" || !reflect.DeepEqual(got.StopAllowIPs, []string{"203.0.113.7", "2001:db8:1::/64"}) {
			t.Fatalf("persisted settings %+v", got)
		}
		spec := sv.spec(got)
		if spec.StopHTML != got.StopHTML || !reflect.DeepEqual(spec.StopAllowIPs, got.StopAllowIPs) {
			t.Fatalf("spec lost pause settings: %+v", spec)
		}
		if err := applySettings(&got, UpdateInput{}); err != nil {
			t.Fatal(err)
		}
		empty := []string{}
		if err := applySettings(&got, UpdateInput{StopAllowIPs: &empty}); err != nil {
			t.Fatal(err)
		}
		if len(got.StopAllowIPs) != 0 {
			t.Fatal("explicit empty list did not clear exceptions")
		}
		if err := sv.save(ctx, &got); err != nil {
			t.Fatal(err)
		}
	}
	all, err := sv.List(ctx)
	if err != nil || len(all) != 2 || len(all[0].StopAllowIPs) != 0 {
		t.Fatalf("list: %+v %v", all, err)
	}
}

func TestStopSettingsValidation(t *testing.T) {
	for _, value := range []string{"bad", "203.0.113.5; return 200;", "example.test", "fe80::1%en0", "0.0.0.0/0", "::/0", "::ffff:0.0.0.0/96", "::", "224.0.0.1"} {
		t.Run(value, func(t *testing.T) {
			s := Site{}
			ips := []string{value}
			if !errors.Is(applySettings(&s, UpdateInput{StopAllowIPs: &ips}), ErrBadStopIPs) {
				t.Fatal("invalid exception accepted")
			}
		})
	}
	many := make([]string, 257)
	if !errors.Is(applySettings(&Site{}, UpdateInput{StopAllowIPs: &many}), ErrBadStopIPs) {
		t.Fatal("exception limit not enforced")
	}
	for _, html := range []string{" ", strings.Repeat("x", (64<<10)+1), "a\x00b", string([]byte{0xff})} {
		mode := "custom"
		if !errors.Is(applySettings(&Site{}, UpdateInput{StopMode: &mode, StopHTML: &html}), ErrBadStopHTML) {
			t.Fatal("invalid custom HTML accepted")
		}
	}
	ips := []string{"203.0.113.7"}
	if !errors.Is(applySettings(&Site{Passthrough: true}, UpdateInput{StopAllowIPs: &ips}), ErrStopUnsupported) {
		t.Fatal("TLS passthrough accepted HTTP exceptions")
	}
}

func TestLinkedPauseExceptionsIntersect(t *testing.T) {
	sv := newTestSvc(t)
	parent := Site{ID: 1, Domain: "parent.test", Type: "static", Root: "/www/parent", Target: TargetSite, Stopped: true, StopMode: "custom", StopHTML: "parent", StopAllowIPs: []string{"203.0.113.0/24", "2001:db8::/32"}}
	child := Site{ID: 2, Domain: "child.test", Type: "proxy", Target: TargetLink, TargetSite: 1}
	spec := sv.specOf(child, map[int64]Site{1: parent})
	if !spec.Stopped || spec.StopHTML != "parent" || !reflect.DeepEqual(spec.StopAllowIPs, parent.StopAllowIPs) {
		t.Fatalf("parent pause not inherited: %+v", spec)
	}
	child.Stopped = true
	child.StopAllowIPs = []string{"203.0.113.8", "198.51.100.1", "2001:db8:1::/48"}
	child.StopMode = "custom"
	child.StopHTML = "child"
	spec = sv.specOf(child, map[int64]Site{1: parent})
	if spec.StopHTML != "child" || !reflect.DeepEqual(spec.StopAllowIPs, []string{"203.0.113.8", "2001:db8:1::/48"}) {
		t.Fatalf("both pauses must apply: %+v", spec)
	}
	parent.StopAllowIPs = nil
	spec = sv.specOf(child, map[int64]Site{1: parent})
	if len(spec.StopAllowIPs) != 0 {
		t.Fatal("child bypassed fully stopped parent")
	}
}

func TestStopBatchOptionalFieldsAndRuntime(t *testing.T) {
	var old, clear BatchInput
	if err := json.Unmarshal([]byte(`{"ids":[1],"action":"stop"}`), &old); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"ids":[1],"action":"stop","stop_allow_ips":[],"stop_html":""}`), &clear); err != nil {
		t.Fatal(err)
	}
	if old.StopAllowIPs != nil || clear.StopAllowIPs == nil || clear.StopHTML == nil {
		t.Fatal("omitted settings cannot be distinguished from clearing")
	}
	if !projectStopped(Site{Stopped: true}) || projectStopped(Site{Stopped: true, StopAllowIPs: []string{"203.0.113.1"}}) || projectStopped(Site{}) {
		t.Fatal("runtime pause does not respect exceptions")
	}
}
