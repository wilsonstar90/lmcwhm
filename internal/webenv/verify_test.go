package webenv

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRuntimePolicyVerificationReadsOnlyAndFindsDrift(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "lwv")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	e := &Env{Home: home}
	if err := os.MkdirAll(filepath.Dir(e.adminSock()), 0700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", e.adminSock())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var drift atomic.Bool
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			line, _ := r.ReadString('\n')
			if !strings.HasPrefix(line, "show ") {
				t.Error("verification wrote runtime", line)
			}
			if strings.Contains(line, "/allow.lst") {
				ip := "192.0.2.1/32"
				if drift.Load() {
					ip = "192.0.2.2/32"
				}
				fmt.Fprintln(c, "0x123 "+ip)
			}
			if strings.Contains(line, "site_bans.map") {
				fmt.Fprintln(c, "0x456 198.51.100.1|a.test 1")
			}
			fmt.Fprintln(c)
			c.Close()
		}
	}()
	x := EdgeIPs{Allow: []string{"192.0.2.1"}}
	bans := map[string]string{"198.51.100.1|a.test": "1"}
	desired, actual, err := e.VerifyLists(context.Background(), x, bans)
	if err != nil || desired != actual {
		t.Fatal(desired, actual, err)
	}
	drift.Store(true)
	desired, actual, err = e.VerifyLists(context.Background(), x, bans)
	if err == nil || desired == actual {
		t.Fatal("runtime mismatch not detected")
	}
}
