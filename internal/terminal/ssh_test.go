package terminal

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNormalizeSSH(t *testing.T) {
	for _, tc := range []struct {
		host, user, want string
		port             int
	}{
		{" server.example.com ", " deploy ", "server.example.com", 0},
		{"203.0.113.7", "root", "203.0.113.7", 2222},
		{"[2001:db8::1]", "ops-user", "2001:db8::1", 22},
		{"::ffff:192.0.2.1", "_ops", "192.0.2.1", 65535},
	} {
		got, err := normalizeSSH(SSHTarget{Host: tc.host, User: tc.user, Port: tc.port})
		if err != nil || got.Host != tc.want || got.Port < 1 {
			t.Errorf("normalize %q: %+v %v", tc.host, got, err)
		}
	}
	for _, host := range []string{"", "-oProxyCommand=bad", "ssh://example.com", "host:22", "a b", "a\nb", "a;b", "a/b", "a@b", "a..b", "-host", "host-", "fe80::1%en0"} {
		if _, err := normalizeSSH(SSHTarget{Host: host, User: "root", Port: 22}); !errors.Is(err, ErrBadSSH) {
			t.Errorf("accepted host %q", host)
		}
	}
	for _, user := range []string{"", "-root", "a b", "root@host", "a;id", "a\nb"} {
		if _, err := normalizeSSH(SSHTarget{Host: "example.com", User: user, Port: 22}); !errors.Is(err, ErrBadSSH) {
			t.Errorf("accepted user %q", user)
		}
	}
	for _, port := range []int{-1, 65536} {
		if _, err := normalizeSSH(SSHTarget{Host: "example.com", User: "root", Port: port}); !errors.Is(err, ErrBadSSH) {
			t.Errorf("accepted port %d", port)
		}
	}
}

// Only inspect argv and tickets. These tests never launch a shell or SSH client.
func TestSSHCommandAndTicket(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	s := New()
	target := SSHTarget{Host: "[2001:db8::1]", User: "deploy", Port: 2222}
	id, err := s.IssueSSH("admin", target)
	if err != nil {
		t.Fatal(err)
	}
	target.Host = "other.example.com"
	ticket, err := s.Redeem(id, "admin")
	if err != nil || ticket.SSH == nil || ticket.SSH.Host != "2001:db8::1" {
		t.Fatalf("ticket target: %+v %v", ticket, err)
	}
	cmd := command(ticket)
	for _, arg := range []string{"StrictHostKeyChecking=ask", "ClearAllForwardings=yes", "ForwardAgent=no", "ForwardX11=no", "PermitLocalCommand=no"} {
		if !slices.Contains(cmd.Args, arg) {
			t.Errorf("missing %s", arg)
		}
	}
	if !slices.Equal(cmd.Args[len(cmd.Args)-7:], []string{"ServerAliveCountMax=3", "-p", "2222", "-l", "deploy", "--", "2001:db8::1"}) {
		t.Fatalf("target argv: %q", cmd.Args)
	}
	if !slices.Contains(cmd.Args, "/dev/null") {
		t.Error("ssh configuration must not run implicit local commands")
	}
	if _, err = s.Redeem(id, "admin"); !errors.Is(err, ErrTicket) {
		t.Fatal("ticket reused")
	}
	id, _ = s.IssueSSH("admin", SSHTarget{Host: "example.com", User: "root"})
	if _, err = s.Redeem(id, "other"); !errors.Is(err, ErrTicket) {
		t.Fatal("other user redeemed SSH ticket")
	}
	id, _ = s.IssueSSH("admin", SSHTarget{Host: "example.com", User: "root"})
	ticket = s.tickets[id]
	ticket.expires = time.Now().Add(-time.Second)
	s.tickets[id] = ticket
	if _, err = s.Redeem(id, "admin"); !errors.Is(err, ErrTicket) {
		t.Fatal("expired ticket accepted")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err = s.IssueSSH("admin", SSHTarget{Host: "example.com", User: "root"}); !errors.Is(err, ErrSSHMissing) {
		t.Fatalf("missing client: %v", err)
	}
}
