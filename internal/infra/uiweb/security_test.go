package uiweb

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const testPort = 41237

func newTestSecurity(t *testing.T, port int) *Security {
	t.Helper()
	return NewSecurity(Policy{Port: port})
}

func newProtectedHandler(called *bool) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusNoContent)
	})
	return next
}

// signIn drives the real /login one-time-code flow and returns the issued cookies.
func signIn(t *testing.T, sec *Security, h http.Handler) []*http.Cookie {
	t.Helper()
	code, err := sec.NewSigninCode()
	if err != nil {
		t.Fatalf("NewSigninCode: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/login?code="+code, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("login status = %d, want 302 (body %q)", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("login Location = %q, want /", loc)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) < 2 {
		t.Fatalf("login issued %d cookies, want session+csrf", len(cookies))
	}
	return cookies
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func withCookies(req *http.Request, cookies []*http.Cookie) {
	for _, c := range cookies {
		req.AddCookie(c)
	}
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestListenLoopbackRefusesNonLoopbackAddresses(t *testing.T) {
	for _, addr := range []string{"localhost:0", "0.0.0.0:0", "[::]:0", "example.com:0"} {
		ln, err := listenLoopbackAddr(addr)
		if err == nil {
			_ = ln.Close()
			t.Fatalf("listenLoopbackAddr(%q) succeeded, want error", addr)
		}
	}

	ln, port, err := ListenLoopback()
	if err != nil {
		t.Fatalf("ListenLoopback: %v", err)
	}
	defer ln.Close()
	if port <= 0 {
		t.Fatalf("ListenLoopback port = %d, want > 0", port)
	}
	host, _, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	if !net.ParseIP(host).IsLoopback() || host != "127.0.0.1" {
		t.Fatalf("ListenLoopback bound %q, want literal 127.0.0.1", host)
	}
}

func TestSecurityRejectsRebindingHostAndCrossSiteRequests(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	called := false
	h := sec.Middleware(newProtectedHandler(&called))
	cookies := signIn(t, sec, h)

	cases := []struct {
		name   string
		mutate func(*http.Request)
	}{
		{"rebinding host", func(r *http.Request) { r.Host = "evil.test:" + itoa(testPort) }},
		{"hostname localhost", func(r *http.Request) { r.Host = "localhost:" + itoa(testPort) }},
		{"cross-origin Origin", func(r *http.Request) { r.Header.Set("Origin", "https://evil.test") }},
		{"null Origin", func(r *http.Request) { r.Header.Set("Origin", "null") }},
		{"Sec-Fetch-Site cross-site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"Sec-Fetch-Site same-site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:"+itoa(testPort)+"/api/approve", nil)
			withCookies(req, cookies)
			if csrf := findCookie(cookies, "envctl_csrf_"+itoa(testPort)); csrf != nil {
				req.Header.Set("X-Envctl-CSRF", csrf.Value)
			}
			req.Header.Set("Origin", "http://127.0.0.1:"+itoa(testPort))
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			tc.mutate(req)

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
			}
			if called {
				t.Fatal("next handler ran despite rejected request")
			}
		})
	}
}

func TestSecurityRequiresSessionForProtectedPaths(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	called := false
	h := sec.Middleware(newProtectedHandler(&called))

	// Unauthenticated GET / must be 401 with headers still applied.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET / = %d, want 401", rec.Code)
	}
	if called {
		t.Fatal("next handler ran for unauthenticated request")
	}

	// Unknown session token must be rejected too.
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/", nil)
	req.AddCookie(&http.Cookie{Name: "envctl_session_" + itoa(testPort), Value: "made-up"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bogus session = %d, want 401", rec.Code)
	}

	// Valid session works.
	cookies := signIn(t, sec, h)
	called = false
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/", nil)
	withCookies(req, cookies)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("authenticated GET / = %d called=%v, want 204 true", rec.Code, called)
	}
}

func TestSecurityRequiresCSRFHeaderOnStateChangingRequests(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	called := false
	h := sec.Middleware(newProtectedHandler(&called))
	cookies := signIn(t, sec, h)
	session := findCookie(cookies, "envctl_session_"+itoa(testPort))
	csrf := findCookie(cookies, "envctl_csrf_"+itoa(testPort))
	if session == nil || csrf == nil {
		t.Fatal("sign-in did not issue session and csrf cookies")
	}
	if !session.HttpOnly || csrf.HttpOnly {
		t.Fatalf("cookie flags wrong: session.HttpOnly=%v csrf.HttpOnly=%v", session.HttpOnly, csrf.HttpOnly)
	}
	if session.SameSite != http.SameSiteStrictMode || csrf.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookies must be SameSite=Strict: session=%v csrf=%v", session.SameSite, csrf.SameSite)
	}

	// POST without CSRF header -> 403.
	called = false
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:"+itoa(testPort)+"/api/approve", nil)
	withCookies(req, cookies)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || called {
		t.Fatalf("POST without CSRF = %d called=%v, want 403 false", rec.Code, called)
	}

	// POST with wrong CSRF header -> 403.
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:"+itoa(testPort)+"/api/approve", nil)
	withCookies(req, cookies)
	req.Header.Set("X-Envctl-CSRF", "wrong")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST with wrong CSRF = %d, want 403", rec.Code)
	}

	// POST with matching CSRF header -> 204.
	called = false
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:"+itoa(testPort)+"/api/approve", nil)
	withCookies(req, cookies)
	req.Header.Set("X-Envctl-CSRF", csrf.Value)
	req.Header.Set("Origin", "http://127.0.0.1:"+itoa(testPort))
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("POST with valid CSRF = %d called=%v, want 204 true", rec.Code, called)
	}

	// GET does not need the CSRF header.
	called = false
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/api/state", nil)
	withCookies(req, cookies)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("GET with session = %d called=%v, want 204 true", rec.Code, called)
	}
}

func TestSecuritySigninCodeIsOneTimeAndExpires(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	now := base
	sec.now = func() time.Time { return now }
	called := false
	h := sec.Middleware(newProtectedHandler(&called))

	code, err := sec.NewSigninCode()
	if err != nil {
		t.Fatalf("NewSigninCode: %v", err)
	}
	if len(code) < 40 {
		t.Fatalf("signin code too short (%d chars), want >= 40", len(code))
	}
	login := func(c string) int {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/login?code="+c, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := login(code); got != http.StatusFound {
		t.Fatalf("first login = %d, want 302", got)
	}
	// Same code cannot be used twice.
	if got := login(code); got != http.StatusUnauthorized {
		t.Fatalf("reused code = %d, want 401", got)
	}
	// Expired code is rejected.
	expired, err := sec.NewSigninCode()
	if err != nil {
		t.Fatalf("NewSigninCode(expired): %v", err)
	}
	now = base.Add(6 * time.Minute)
	if got := login(expired); got != http.StatusUnauthorized {
		t.Fatalf("expired code = %d, want 401", got)
	}
}

func TestSecurityLoginRateLimitBlocksAfterTenFailures(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	sec.now = func() time.Time { return now }
	called := false
	h := sec.Middleware(newProtectedHandler(&called))

	login := func(c string) int {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/login?code="+c, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < 10; i++ {
		if got := login("bad"); got != http.StatusUnauthorized {
			t.Fatalf("bad attempt %d = %d, want 401", i+1, got)
		}
	}
	valid, err := sec.NewSigninCode()
	if err != nil {
		t.Fatalf("NewSigninCode: %v", err)
	}
	if got := login(valid); got != http.StatusTooManyRequests {
		t.Fatalf("locked login = %d, want 429", got)
	}
	// After the window passes, login works again.
	now = now.Add(time.Minute)
	if got := login(valid); got != http.StatusFound {
		t.Fatalf("login after rate-limit window = %d, want 302", got)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	sec := newTestSecurity(t, testPort)
	called := false
	h := sec.Middleware(newProtectedHandler(&called))

	check := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		csp := rec.Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'none'", "script-src 'self'", "connect-src 'self'", "frame-ancestors 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("CSP %q missing %q", csp, want)
			}
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("X-Frame-Options = %q, want DENY", got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("Referrer-Policy = %q, want no-referrer", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
	}

	// Error response still carries every header.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET / = %d, want 401", rec.Code)
	}
	check(rec)

	// Authorized response too.
	cookies := signIn(t, sec, h)
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/", nil)
	withCookies(req, cookies)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("authorized GET / = %d, want 204", rec.Code)
	}
	check(rec)

	// Login response also carries headers and no code is echoed in body.
	code, _ := sec.NewSigninCode()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(testPort)+"/login?code="+code, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("login = %d, want 302", rec.Code)
	}
	check(rec)
	body, _ := io.ReadAll(rec.Body)
	if strings.Contains(string(body), code) {
		t.Fatal("login response echoed the one-time code")
	}
}

func TestSecuritySessionCookieNamesIncludePort(t *testing.T) {
	secA := newTestSecurity(t, 41237)
	secB := newTestSecurity(t, 41238)
	called := false
	hA := secA.Middleware(newProtectedHandler(&called))
	hB := secB.Middleware(newProtectedHandler(&called))

	cookiesA := signInWithPort(t, secA, hA, 41237)
	cookiesB := signInWithPort(t, secB, hB, 41238)
	namesA := cookieNames(cookiesA)
	namesB := cookieNames(cookiesB)
	if !slices.Contains(namesA, "envctl_session_41237") || !slices.Contains(namesA, "envctl_csrf_41237") {
		t.Fatalf("port A cookie names = %v", namesA)
	}
	if !slices.Contains(namesB, "envctl_session_41238") || !slices.Contains(namesB, "envctl_csrf_41238") {
		t.Fatalf("port B cookie names = %v", namesB)
	}
}

func cookieNames(cookies []*http.Cookie) []string {
	names := make([]string, 0, len(cookies))
	for _, c := range cookies {
		names = append(names, c.Name)
	}
	return names
}

// signInWithPort is signIn for a security instance bound to another port.
func signInWithPort(t *testing.T, sec *Security, h http.Handler, port int) []*http.Cookie {
	t.Helper()
	code, err := sec.NewSigninCode()
	if err != nil {
		t.Fatalf("NewSigninCode: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+itoa(port)+"/login?code="+code, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("login port %d status = %d, want 302", port, rec.Code)
	}
	return rec.Result().Cookies()
}
