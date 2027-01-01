// Package uiweb serves the envctl local web console: loopback-only HTTP,
// one-time sign-in codes, SSE progress and embedded assets.
package uiweb

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultCodeTTL            = 5 * time.Minute
	maxLoginAttemptsPerMinute = 10
	csrfHeader                = "X-Envctl-CSRF"
	contentSecurityPolicy     = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
	listenAttempts            = 5
)

// Policy configures the local web console security boundary.
type Policy struct {
	Port        int
	CodeTTL     time.Duration
	SessionName string
	CSRFName    string
}

func (p Policy) normalized() Policy {
	if p.CodeTTL <= 0 {
		p.CodeTTL = defaultCodeTTL
	}
	if p.SessionName == "" {
		p.SessionName = fmt.Sprintf("envctl_session_%d", p.Port)
	}
	if p.CSRFName == "" {
		p.CSRFName = fmt.Sprintf("envctl_csrf_%d", p.Port)
	}
	return p
}

// Security owns the in-memory sign-in codes, sessions and rate limits for one
// server instance. Sessions and codes die with the process.
type Security struct {
	policy         Policy
	allowedHosts   map[string]struct{}
	allowedOrigins map[string]struct{}

	mu       sync.Mutex
	codes    map[[32]byte]time.Time
	sessions map[string]string      // session token -> csrf token
	attempts map[string][]time.Time // remote host -> failed login timestamps

	now       func() time.Time
	randomTok func() (string, error)
}

// NewSecurity builds the security boundary for a server on p.Port.
func NewSecurity(p Policy) *Security {
	p = p.normalized()
	host4 := fmt.Sprintf("127.0.0.1:%d", p.Port)
	host6 := fmt.Sprintf("[::1]:%d", p.Port)
	s := &Security{
		policy:         p,
		allowedHosts:   map[string]struct{}{strings.ToLower(host4): {}, strings.ToLower(host6): {}},
		allowedOrigins: map[string]struct{}{"http://" + host4: {}, "http://" + host6: {}},
		codes:          make(map[[32]byte]time.Time),
		sessions:       make(map[string]string),
		attempts:       make(map[string][]time.Time),
		now:            time.Now,
		randomTok:      randomToken,
	}
	return s
}

// Policy returns the normalized policy in use.
func (s *Security) Policy() Policy { return s.policy }

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// listenLoopbackAddr accepts only literal loopback IPs. Hostnames such as
// "localhost" are refused because they can resolve to arbitrary addresses.
func listenLoopbackAddr(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("refusing non-loopback listen address %q", addr)
	}
	return net.Listen("tcp", addr)
}

// ListenLoopback binds an ephemeral port on literal 127.0.0.1 and returns the
// listener plus the chosen port. It retries a few times because Windows can
// refuse ephemeral ports that fall into an excluded/reserved range.
func ListenLoopback() (net.Listener, int, error) {
	var lastErr error
	for attempt := 0; attempt < listenAttempts; attempt++ {
		ln, err := listenLoopbackAddr("127.0.0.1:0")
		if err != nil {
			lastErr = err
			continue
		}
		tcpAddr, ok := ln.Addr().(*net.TCPAddr)
		if !ok {
			//nolint:errcheck // best-effort cleanup before retrying the bind.
			_ = ln.Close()
			lastErr = errors.New("listener is not TCP")
			continue
		}
		return ln, tcpAddr.Port, nil
	}
	if lastErr == nil {
		lastErr = errors.New("unable to bind loopback listener")
	}
	return nil, 0, lastErr
}

// NewSigninCode mints a one-time 256-bit code valid for Policy.CodeTTL.
func (s *Security) NewSigninCode() (string, error) {
	code, err := s.randomTok()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(code))
	s.mu.Lock()
	now := s.now()
	for k, exp := range s.codes {
		if !now.Before(exp) {
			delete(s.codes, k)
		}
	}
	s.codes[sum] = now.Add(s.policy.CodeTTL)
	s.mu.Unlock()
	return code, nil
}

func (s *Security) consumeSigninCode(code string) bool {
	if code == "" {
		return false
	}
	sum := sha256.Sum256([]byte(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.codes[sum]
	if !ok {
		return false
	}
	delete(s.codes, sum)
	return s.now().Before(exp)
}

// Middleware enforces the loopback trust boundary: Host/Origin/Sec-Fetch-Site
// checks first, sign-in via one-time code at /login, session cookie on every
// other path, and CSRF header on state-changing methods.
func (s *Security) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w.Header())

		if !s.validHost(r.Host) || !s.validOrigin(r.Header.Get("Origin")) || !s.validFetchSite(r.Header.Get("Sec-Fetch-Site")) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		if r.URL.Path == "/login" {
			s.handleLogin(w, r)
			return
		}

		csrf, ok := s.authenticate(r)
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if isStateChanging(r.Method) {
			headerToken := r.Header.Get(csrfHeader)
			cookieToken := ""
			if c, err := r.Cookie(s.policy.CSRFName); err == nil {
				cookieToken = c.Value
			}
			if !secureEqual(headerToken, csrf) || !secureEqual(cookieToken, csrf) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func setSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
}

func (s *Security) validHost(host string) bool {
	_, ok := s.allowedHosts[strings.ToLower(host)]
	return ok
}

func (s *Security) validOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	_, ok := s.allowedOrigins[strings.ToLower(origin)]
	return ok
}

func (s *Security) validFetchSite(site string) bool {
	if site == "" {
		return true
	}
	return site == "same-origin" || site == "none"
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// authenticate validates the session cookie and returns the session's CSRF
// token. Sessions live only in memory.
func (s *Security) authenticate(r *http.Request) (string, bool) {
	c, err := r.Cookie(s.policy.SessionName)
	if err != nil || c.Value == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	csrf, ok := s.sessions[c.Value]
	if !ok {
		return "", false
	}
	return csrf, true
}

func (s *Security) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ip := remoteHost(r.RemoteAddr)
	if !s.allowLoginAttempt(ip) {
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	code := r.URL.Query().Get("code")
	if !s.consumeSigninCode(code) {
		s.recordLoginFailure(ip)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	s.resetLoginAttempts(ip)

	sessionToken, csrfToken, err := s.newSession()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // loopback HTTP only: Secure would block http://127.0.0.1; HttpOnly + SameSite=Strict set.
		Name:     s.policy.SessionName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // readable by design for double-submit CSRF on loopback HTTP; SameSite=Strict set.
		Name:     s.policy.CSRFName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false,
		SameSite: http.SameSiteStrictMode,
	})
	w.Header().Set("Location", "/")
	w.WriteHeader(http.StatusFound)
}

func (s *Security) newSession() (string, string, error) {
	sessionToken, err := s.randomTok()
	if err != nil {
		return "", "", err
	}
	csrfToken, err := s.randomTok()
	if err != nil {
		return "", "", err
	}
	s.mu.Lock()
	s.sessions[sessionToken] = csrfToken
	s.mu.Unlock()
	return sessionToken, csrfToken, nil
}

func remoteHost(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}

func (s *Security) allowLoginAttempt(ip string) bool {
	cutoff := s.now().Add(-time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.attempts[ip]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(s.attempts, ip)
	} else {
		s.attempts[ip] = kept
	}
	return len(kept) < maxLoginAttemptsPerMinute
}

func (s *Security) recordLoginFailure(ip string) {
	s.mu.Lock()
	s.attempts[ip] = append(s.attempts[ip], s.now())
	s.mu.Unlock()
}

func (s *Security) resetLoginAttempts(ip string) {
	s.mu.Lock()
	delete(s.attempts, ip)
	s.mu.Unlock()
}

func secureEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
