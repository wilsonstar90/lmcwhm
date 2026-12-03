package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/wilsonstar90/lmcwhm/internal/auth"
)

const (
	sessionCookie = "lmcwhm_session"
	entryCookie   = "lmcwhm_entry"
)

type ctxKey int

const sessionKey ctxKey = iota

// notFound mimics a plain web server so a gated panel does not reveal itself.
func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte("<html><head><title>404 Not Found</title></head><body><center><h1>404 Not Found</h1></center><hr><center>nginx</center></body></html>"))
}

// unauthorized answers a visitor who has not passed the gates, as the panel
// settings say (未認證響應狀態): a plain web server's error page, or for 444
// a closed connection.
func unauthorized(w http.ResponseWriter, status int) {
	if status == 0 || status == http.StatusNotFound {
		notFound(w)
		return
	}
	if status == 444 {
		if hj, ok := w.(http.Hijacker); ok {
			if c, _, err := hj.Hijack(); err == nil {
				c.Close()
				return
			}
		}
		// HTTP/2 cannot be hijacked: abort the stream without a response.
		panic(http.ErrAbortHandler)
	}
	text := fmt.Sprintf("%d %s", status, http.StatusText(status))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, "<html><head><title>%s</title></head><body><center><h1>%s</h1></center><hr><center>nginx</center></body></html>", text, text)
}

// gate applies, in aaPanel order: authorized IPs → bound domain → BasicAuth →
// security entry. Only after all pass does a request reach the router.
func (s *Server) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(mcpAPIUserKey{}).(auth.User); ok {
			next.ServeHTTP(w, r)
			return
		}
		address := s.requestAddress(r)
		r = r.WithContext(context.WithValue(r.Context(), resolvedAddressKey{}, address))
		if !address.Known {
			http.Error(w, "Visitor address unavailable", http.StatusServiceUnavailable)
			return
		}
		cfg := s.Settings.Get()
		if s.Firewall != nil {
			blocked, err := s.Firewall.HTTPBlocked(r.Context(), s.clientIP(r), r.UserAgent())
			if err != nil {
				http.Error(w, "Service unavailable", http.StatusServiceUnavailable)
				return
			}
			if blocked {
				unauthorized(w, cfg.UnauthStatus)
				return
			}
		}

		if !cfg.IPAllowed(net.ParseIP(s.clientIP(r))) {
			unauthorized(w, cfg.UnauthStatus)
			return
		}

		// MCP clients authenticate with a bearer token, and share links (/s/)
		// carry their own token, instead of the browser gates (bound domain,
		// BasicAuth, security entry).
		// REST calls with an API token are authenticated in requireAuth.
		apiToken := strings.HasPrefix(r.URL.Path, "/api/v1/") && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer lmc_")
		if r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/") || strings.HasPrefix(r.URL.Path, "/s/") || apiToken {
			next.ServeHTTP(w, r)
			return
		}

		if cfg.BindDomain != "" {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if !strings.EqualFold(host, cfg.BindDomain) {
				unauthorized(w, cfg.UnauthStatus)
				return
			}
		}

		if cfg.BasicAuthUser != "" {
			u, p, ok := r.BasicAuth()
			if !ok || subtle.ConstantTimeCompare([]byte(u), []byte(cfg.BasicAuthUser)) != 1 ||
				bcrypt.CompareHashAndPassword([]byte(cfg.BasicAuthHash), []byte(p)) != nil {
				w.Header().Set("WWW-Authenticate", `Basic realm="lmcwhm"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}

		if cfg.SecurityEntry != "" {
			if r.URL.Path == cfg.SecurityEntry || r.URL.Path == cfg.SecurityEntry+"/" {
				http.SetCookie(w, &http.Cookie{
					Name: entryCookie, Value: s.entryToken(cfg.SecurityEntry), Path: "/", MaxAge: 30 * 24 * 3600,
					HttpOnly: true, Secure: s.externalTLS(r), SameSite: http.SameSiteLaxMode,
				})
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			if !s.hasEntry(r, cfg.SecurityEntry) {
				unauthorized(w, cfg.UnauthStatus)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// entryToken binds the cookie to the current entry path, so changing the entry
// invalidates every previously issued entry cookie.
func (s *Server) entryToken(entry string) string {
	m := hmac.New(sha256.New, []byte(s.secret))
	m.Write([]byte("entry:" + entry))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Server) hasEntry(r *http.Request, entry string) bool {
	if c, err := r.Cookie(entryCookie); err == nil && hmac.Equal([]byte(c.Value), []byte(s.entryToken(entry))) {
		return true
	}
	// A logged-in session implies the entry was passed earlier.
	if c, err := r.Cookie(sessionCookie); err == nil {
		if _, err := s.Auth.Resolve(r.Context(), c.Value); err == nil {
			return true
		}
	}
	return false
}

// requireAuth resolves the session cookie and enforces the CSRF header on
// state-changing requests.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := r.Context().Value(mcpAPIUserKey{}).(auth.User); ok {
			if !allowed(u, r) {
				writeErr(w, http.StatusForbidden, errForbidden)
				return
			}
			next.ServeHTTP(w, s.withUser(r, auth.Session{User: u}))
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			// Scripts use API tokens instead of a session (no CSRF: not a browser).
			if u, ok := s.tokenUser(r); ok {
				if !allowed(u, r) {
					writeErr(w, http.StatusForbidden, errForbidden)
					return
				}
				next.ServeHTTP(w, s.withUser(r, auth.Session{User: u}))
				return
			}
			if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
				notFound(w) // a wrong token learns nothing (it skipped the entry gate)
				return
			}
			writeErr(w, http.StatusUnauthorized, auth.ErrNoSession)
			return
		}
		sess, err := s.Auth.Resolve(r.Context(), c.Value)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, auth.ErrNoSession)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRF)) != 1 {
				writeErr(w, http.StatusForbidden, errCSRF)
				return
			}
		}
		if !allowed(sess.User, r) {
			writeErr(w, http.StatusForbidden, errForbidden)
			return
		}
		next.ServeHTTP(w, s.withUser(r, sess))
	})
}

func sessionFrom(r *http.Request) auth.Session {
	s, _ := r.Context().Value(sessionKey).(auth.Session)
	return s
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
