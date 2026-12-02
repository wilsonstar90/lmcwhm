// Package terminal bridges a browser xterm.js over WebSocket to a PTY running
// a host shell, container exec, or interactive OpenSSH client.
package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"

	"github.com/wilsonstar90/lmcwhm/internal/settings"
)

var (
	ErrBadTarget  = errors.New("terminal.invalid_target")
	ErrTicket     = errors.New("terminal.invalid_ticket")
	ErrBadSSH     = errors.New("terminal.invalid_ssh")
	ErrSSHMissing = errors.New("terminal.ssh_missing")
)

var containerRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.\-]{0,127}$`)
var sshUserRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
var sshHostLabelRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// SSHTarget identifies an interactive SSH connection made from the panel host.
type SSHTarget struct {
	Host string `json:"host"`
	User string `json:"user"`
	Port int    `json:"port"`
}

func normalizeSSH(t SSHTarget) (SSHTarget, error) {
	t.Host, t.User = strings.TrimSpace(t.Host), strings.TrimSpace(t.User)
	if strings.HasPrefix(t.Host, "[") && strings.HasSuffix(t.Host, "]") {
		t.Host = strings.TrimSuffix(strings.TrimPrefix(t.Host, "["), "]")
	}
	if t.Port == 0 {
		t.Port = 22
	}
	if t.Port < 1 || t.Port > 65535 || !sshUserRe.MatchString(t.User) {
		return t, ErrBadSSH
	}
	if addr, err := netip.ParseAddr(t.Host); err == nil {
		if addr.Zone() != "" {
			return t, ErrBadSSH
		}
		t.Host = addr.Unmap().String()
	} else {
		if len(t.Host) == 0 || len(t.Host) > 253 {
			return t, ErrBadSSH
		}
		for _, label := range strings.Split(strings.TrimSuffix(t.Host, "."), ".") {
			if !sshHostLabelRe.MatchString(label) {
				return t, ErrBadSSH
			}
		}
	}
	return t, nil
}

// Ticket authorises one terminal connection shortly after the password was re-entered.
type Ticket struct {
	User      string
	SSH       *SSHTarget
	Container string // "" = host shell
	Shell     string // in a container: "bash", "sh" or "" (bash when present)
	Root      bool   // in a container: exec as uid 0
	expires   time.Time
}

type Service struct {
	mu      sync.Mutex
	tickets map[string]Ticket
}

func New() *Service { return &Service{tickets: map[string]Ticket{}} }

// Issue returns a single-use ticket valid for 30 seconds.
func (s *Service) Issue(user, container, shell string, root bool) (string, error) {
	if container != "" && !containerRe.MatchString(container) {
		return "", ErrBadTarget
	}
	if shell != "" && shell != "bash" && shell != "sh" {
		return "", ErrBadTarget
	}
	return s.issue(Ticket{User: user, Container: container, Shell: shell, Root: root}), nil
}

func (s *Service) IssueSSH(user string, target SSHTarget) (string, error) {
	target, err := normalizeSSH(target)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		return "", ErrSSHMissing
	}
	return s.issue(Ticket{User: user, SSH: &target}), nil
}

func (s *Service) issue(ticket Ticket) string {
	id := settings.RandomString(32, settings.Alnum)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, t := range s.tickets {
		if now.After(t.expires) {
			delete(s.tickets, k)
		}
	}
	ticket.expires = now.Add(30 * time.Second)
	s.tickets[id] = ticket
	return id
}

// Redeem consumes a ticket issued to user.
func (s *Service) Redeem(id, user string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tickets[id]
	delete(s.tickets, id)
	if !ok || t.User != user || time.Now().After(t.expires) {
		return Ticket{}, ErrTicket
	}
	return t, nil
}

func command(t Ticket) *exec.Cmd {
	if t.SSH != nil {
		cmd := exec.Command("ssh", "-tt", "-F", "/dev/null", "-o", "StrictHostKeyChecking=ask", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "PermitLocalCommand=no", "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=30", "-o", "ServerAliveCountMax=3", "-p", strconv.Itoa(t.SSH.Port), "-l", t.SSH.User, "--", t.SSH.Host)
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
		return cmd
	}
	if t.Container != "" {
		args := []string{"exec", "-it", "-e", "TERM=xterm-256color"}
		if t.Root {
			args = append(args, "-u", "0")
		}
		args = append(args, t.Container)
		if t.Shell != "" {
			return exec.Command("docker", append(args, t.Shell)...)
		}
		return exec.Command("docker", append(args, "sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi")...)
	}
	shell := "/bin/bash"
	if _, err := os.Stat(shell); err != nil {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell, "-l")
	home, err := os.UserHomeDir()
	if err != nil {
		home = "/"
	}
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "HOME="+home)
	return cmd
}

// message is a client → server frame: input data or a resize.
type message struct {
	Type string `json:"t"` // "i" input | "r" resize
	Data string `json:"d,omitempty"`
	Cols uint16 `json:"c,omitempty"`
	Rows uint16 `json:"r,omitempty"`
}

// Serve runs the session until either side closes. Output is sent as binary frames.
func Serve(ctx context.Context, c *websocket.Conn, t Ticket) error {
	cmd := command(t)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 120, Rows: 32})
	if err != nil {
		c.Close(websocket.StatusInternalError, "cannot start shell")
		return err
	}
	defer func() {
		f.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		cmd.Wait()
	}()
	c.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		defer cancel()
		buf := make([]byte, 32<<10)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				if werr := c.Write(ctx, websocket.MessageBinary, buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
					c.Close(websocket.StatusNormalClosure, "exited")
				}
				return
			}
		}
	}()

	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return nil
		}
		var m message
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.Type {
		case "i":
			if _, err := f.Write([]byte(m.Data)); err != nil {
				return nil
			}
		case "r":
			if m.Cols > 0 && m.Rows > 0 {
				pty.Setsize(f, &pty.Winsize{Cols: m.Cols, Rows: m.Rows})
			}
		}
	}
}
