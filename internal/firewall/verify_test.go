package firewall

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestKernelFingerprintExcludesCountersAndTimedMemberships(t *testing.T) {
	base := `{"nftables":[{"metainfo":{"version":"1"}},{"table":{"family":"inet","name":"lmcwhm","handle":3}},{"set":{"name":"ban4","elem":[{"elem":{"val":"192.0.2.1","expires":32}}]}},{"rule":{"chain":"input","expr":[{"counter":{"packets":3,"bytes":500}},{"drop":null}]}}]}`
	a, err := kernelHash([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.ReplaceAll(strings.ReplaceAll(base, `"packets":3`, `"packets":7`), `"handle":3`, `"handle":19`)
	changed = strings.ReplaceAll(changed, `"elem":[{"elem":{"val":"192.0.2.1","expires":32}}]`, `"elem":[]`)
	b, err := kernelHash([]byte(changed))
	if err != nil || a != b {
		t.Fatal("natural runtime changes marked drift", err)
	}
	b, err = kernelHash([]byte(strings.ReplaceAll(changed, `"drop":null`, `"accept":null`)))
	if err != nil || a == b {
		t.Fatal("rule change hidden", err)
	}
}
func TestKernelReadbackDoesNotMutateAndDetectsDrift(t *testing.T) {
	sv, _ := newSvc(t)
	ctx := context.Background()
	c, _ := sv.Config(ctx)
	c.Enabled = true
	if err := sv.saveConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	body := `{"nftables":[{"chain":{"name":"input","policy":"drop"}}]}`
	script := "#!/bin/sh\nif [ \"$1\" != \"-j\" ]; then exit 11; fi\nprintf '%s' '" + body + "'\n"
	if err := os.WriteFile(sv.nft, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	sv.captureKernel(ctx, c)
	if got := sv.VerifyKernel(ctx); got.State != "applied" || got.Desired != got.Actual {
		t.Fatal(got)
	}
	if err := os.WriteFile(sv.nft, []byte(strings.ReplaceAll(script, "drop", "accept")), 0700); err != nil {
		t.Fatal(err)
	}
	if got := sv.VerifyKernel(ctx); got.State != "error" {
		t.Fatal("runtime drift acknowledged", got)
	}
	if sv.Checks()["kernel"].State != "error" {
		t.Fatal("check not retained")
	}
}
