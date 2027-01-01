package uiweb

import (
	"bufio"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eajdias/envctl/internal/domain/repository"
)

func testAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html><html><head><link rel="stylesheet" href="/app.css"></head><body><h1>envctl ui</h1><script src="/app.js"></script></body></html>`)},
		"app.css":    &fstest.MapFile{Data: []byte("body{margin:0}")},
		"app.js":     &fstest.MapFile{Data: []byte("console.log('envctl');")},
	}
}

func newTestServer(t *testing.T, assets fstest.MapFS) *Server {
	t.Helper()
	srv, err := NewServer(Policy{}, assets)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv
}

func TestNewServerSigninURLIsLoopbackWithOneTimeCode(t *testing.T) {
	srv := newTestServer(t, testAssets())
	defer srv.Close()

	signin := srv.SigninURL()
	u, err := url.Parse(signin)
	if err != nil {
		t.Fatalf("parse SigninURL %q: %v", signin, err)
	}
	if u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "0" {
		t.Fatalf("SigninURL host = %q, want http://127.0.0.1:<port>", signin)
	}
	if u.Path != "/login" {
		t.Fatalf("SigninURL path = %q, want /login", u.Path)
	}
	if code := u.Query().Get("code"); len(code) < 40 {
		t.Fatalf("SigninURL code = %q (len %d), want >= 40 chars", code, len(code))
	}
}

func TestServerHandlerServesEmbeddedAssetsAfterSignin(t *testing.T) {
	srv := newTestServer(t, testAssets())
	defer srv.Close()

	// Unauthenticated asset request is 401.
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
	req.Host = hostPort(srv)
	rec := newRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET / = %d, want 401", rec.Code)
	}

	// Drive login against Handler with the server's real Host/port.
	u, _ := url.Parse(srv.SigninURL())
	cookies := loginThroughHandler(t, srv, u.RequestURI())
	if len(cookies) < 2 {
		t.Fatalf("login issued %d cookies, want >= 2", len(cookies))
	}

	cases := []struct{ path, want string }{
		{"/", "<h1>envctl ui</h1>"},
		{"/", `<script src="/app.js"></script>`},
		{"/app.css", "body{margin:0}"},
		{"/app.js", "console.log('envctl');"},
	}
	for _, tc := range cases {
		r, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1"+tc.path, nil)
		r.Host = hostPort(srv)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		rr := newRecorder()
		srv.Handler().ServeHTTP(rr, r)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", tc.path, rr.Code)
		}
		if !strings.Contains(rr.Body.String(), tc.want) {
			t.Fatalf("GET %s body = %q, want substring %q", tc.path, rr.Body.String(), tc.want)
		}
	}
}

func newRecorder() *httptest.ResponseRecorder { return httptest.NewRecorder() }

func hostPort(srv *Server) string { return "127.0.0.1:" + strconv.Itoa(srv.Port()) }

func loginThroughHandler(t *testing.T, srv *Server, requestURI string) []*http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+requestURI, nil)
	req.Host = hostPort(srv)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("login through handler = %d, want 302 (body %q)", rec.Code, rec.Body.String())
	}
	return rec.Result().Cookies()
}

func TestServerSSEStreamsPublishedEvents(t *testing.T) {
	srv := newTestServer(t, testAssets())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	base := "http://" + hostPort(srv)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	// Sign in (follows 302 to /).
	resp, err := client.Get(srv.SigninURL())
	if err != nil {
		t.Fatalf("sign-in GET: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in final status = %d, want 200", resp.StatusCode)
	}

	// Connect to SSE and wait for the connection comment before publishing.
	sseResp, err := client.Get(base + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	if ct := sseResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type = %q, want text/event-stream", ct)
	}
	reader := bufio.NewReader(sseResp.Body)

	ev := repository.ProgressEvent{
		Type:    repository.EventDiagnostic,
		Command: "doctor",
		Message: "hello from test",
		At:      time.Now(),
	}
	srv.Publish(ev)

	deadline := time.Now().Add(3 * time.Second)
	var dataLine string
	for time.Now().Before(deadline) && dataLine == "" {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("reading SSE stream: %v", err)
		}
		if strings.HasPrefix(line, "data: ") {
			dataLine = strings.TrimSpace(strings.TrimPrefix(line, "data: "))
		}
	}
	if dataLine == "" {
		t.Fatal("no data: line received from SSE stream")
	}
	var got repository.ProgressEvent
	if err := json.Unmarshal([]byte(dataLine), &got); err != nil {
		t.Fatalf("SSE payload %q is not JSON: %v", dataLine, err)
	}
	if got.Type != repository.EventDiagnostic || got.Message != "hello from test" || got.Command != "doctor" {
		t.Fatalf("SSE event mismatch: %+v", got)
	}

	_ = sseResp.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned error on cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after context cancel")
	}
}

func TestServerStateEndpointReturnsSnapshot(t *testing.T) {
	srv := newTestServer(t, testAssets())
	defer srv.Close()
	srv.Publish(repository.ProgressEvent{Type: repository.EventDiagnostic, Message: "snap"})

	u, _ := url.Parse(srv.SigninURL())
	cookies := loginThroughHandler(t, srv, u.RequestURI())

	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/api/state", nil)
	req.Host = hostPort(srv)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := newRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d, want 200", rec.Code)
	}
	var body struct {
		Events []repository.ProgressEvent `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /api/state: %v", err)
	}
	if len(body.Events) != 1 || body.Events[0].Message != "snap" {
		t.Fatalf("/api/state events = %+v, want one snap event", body.Events)
	}
}

func TestRealWebAssetsArePresentAndCSPCompatible(t *testing.T) {
	assets := os.DirFS("../../../configs/web")
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		t.Fatalf("read configs/web/index.html: %v", err)
	}
	html := string(index)
	for _, want := range []string{`href="/app.css"`, `src="/app.js"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, forbidden := range []string{"<style", " style=", "<script>", "onclick="} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("index.html contains CSP-forbidden inline construct %q", forbidden)
		}
	}
	if _, err := fs.ReadFile(assets, "app.css"); err != nil {
		t.Fatalf("read configs/web/app.css: %v", err)
	}
	js, err := fs.ReadFile(assets, "app.js")
	if err != nil {
		t.Fatalf("read configs/web/app.js: %v", err)
	}
	if strings.Contains(string(js), `style="`) {
		t.Fatal("app.js injects inline style attributes, which CSP blocks")
	}
	if strings.Contains(string(js), "http://") || strings.Contains(string(js), "https://") {
		t.Fatal("app.js references external URLs, breaking offline/self-contained contract")
	}
	for _, want := range []string{"audit.done", "auditing", "indeterminate", "audit.diagnostic"} {
		if !strings.Contains(string(js), want) {
			t.Fatalf("app.js missing audit progress hook %q", want)
		}
	}
	if !strings.Contains(html, `id="bar"`) {
		t.Fatal("index.html missing #bar progress container")
	}
	for _, want := range []string{`id="tab-optimizations"`, `id="view-optimizations"`, `id="optimizations-list"`, `id="opt-log"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html missing optimizations tab element %q", want)
		}
	}
	for _, want := range []string{"optimizations", "data-run-opt", "source_command", "credit_url"} {
		if !strings.Contains(string(js), want) {
			t.Fatalf("app.js missing optimizations hook %q", want)
		}
	}
}

func TestServeShutdownReleasesListener(t *testing.T) {
	srv := newTestServer(t, testAssets())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop")
	}
	if resp, err := http.Get("http://" + hostPort(srv) + "/"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("server still accepting connections after shutdown")
	}
}
