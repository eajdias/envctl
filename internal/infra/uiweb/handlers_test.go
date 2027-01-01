package uiweb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/usecase"
)

type fakeAuditExecutor struct {
	report *usecase.AuditReport
}

func (f *fakeAuditExecutor) Execute(ctx context.Context) (*usecase.AuditReport, error) {
	return f.report, nil
}

type repairCounter struct {
	mu    sync.Mutex
	calls int
}

func (c *repairCounter) inc() {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
}

func (c *repairCounter) get() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

type consoleHandle struct {
	srv    *Server
	uc     *usecase.UIConsoleUseCase
	base   string
	client *http.Client
	csrf   string
	cancel context.CancelFunc
	done   chan error
}

func startConsole(t *testing.T, diags []entity.Diagnostic, fsMgr *filesystem.FileSystemManager, repairs map[string]func(context.Context) error) *consoleHandle {
	t.Helper()
	return startConsoleWith(t, diags, fsMgr, repairs, nil)
}

func startConsoleWith(t *testing.T, diags []entity.Diagnostic, fsMgr *filesystem.FileSystemManager, repairs map[string]func(context.Context) error, configure func(*usecase.UIConsoleUseCase)) *consoleHandle {
	t.Helper()
	if fsMgr == nil {
		fsMgr = filesystem.NewFileSystemManager()
	}
	srv, err := NewServer(Policy{}, testAssets())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	uc := usecase.NewUIConsoleUseCase(
		&fakeAuditExecutor{report: &usecase.AuditReport{Diagnostics: diags, TotalChecks: len(diags)}},
		fsMgr,
		srv,
		repairs,
	)
	if configure != nil {
		configure(uc)
	}
	RegisterConsoleHandlers(srv, uc)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	base := "http://" + hostPort(srv)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	resp, err := client.Get(srv.SigninURL())
	if err != nil {
		cancel()
		t.Fatalf("sign in: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("sign in final status = %d, want 200", resp.StatusCode)
	}
	u, _ := url.Parse(base)
	var csrf string
	for _, c := range jar.Cookies(u) {
		if c.Name == "envctl_csrf_"+portString(srv) {
			csrf = c.Value
		}
	}
	if csrf == "" {
		cancel()
		t.Fatal("csrf cookie missing after sign-in")
	}

	h := &consoleHandle{srv: srv, uc: uc, base: base, client: client, csrf: csrf, cancel: cancel, done: done}
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		_ = srv.Close()
	})
	return h
}

func portString(srv *Server) string {
	return fmt.Sprintf("%d", srv.Port())
}

func (h *consoleHandle) do(t *testing.T, method, path string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, h.base+path, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if headers != nil && headers["csrf"] != "" {
		req.Header.Set("X-Envctl-CSRF", h.csrf)
	}
	for k, v := range headers {
		if k == "csrf" {
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestConsoleHandlersRequireSessionAndCSRF(t *testing.T) {
	h := startConsole(t, nil, nil, nil)

	// No session at all -> 401.
	anon := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequest(http.MethodPost, h.base+"/api/audit", nil)
	resp, err := anon.Do(req)
	if err != nil {
		t.Fatalf("anon POST /api/audit: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous POST /api/audit = %d, want 401", resp.StatusCode)
	}

	// Session cookie but missing CSRF header -> 403.
	if code, _ := h.do(t, http.MethodPost, "/api/audit", nil, nil); code != http.StatusForbidden {
		t.Fatalf("POST without CSRF = %d, want 403", code)
	}

	// Session + CSRF but cross-site Origin -> 403.
	if code, _ := h.do(t, http.MethodPost, "/api/audit", nil, map[string]string{"csrf": "1", "Origin": "https://evil.test"}); code != http.StatusForbidden {
		t.Fatalf("POST with evil Origin = %d, want 403", code)
	}

	// Valid session + CSRF -> 200.
	if code, _ := h.do(t, http.MethodPost, "/api/audit", nil, map[string]string{"csrf": "1"}); code != http.StatusOK {
		t.Fatalf("POST with session+CSRF = %d, want 200", code)
	}
}

func TestConsoleHandlersAuditPreviewApplyUndoRestore(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "bashrc")
	if err := os.WriteFile(live, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed live file: %v", err)
	}
	repairErr := entity.Error("Shell", "bashrc", "dead shim", "envctl run shell").WithCode("shell.bashrc").WithPrimaryAction("envctl run shell")
	manual := entity.Info("OpenCode", "worktree", "prunable").WithCode("worktree.prunable")

	fsMgr := filesystem.NewFileSystemManager()
	counter := &repairCounter{}
	repairs := map[string]func(context.Context) error{
		"shell.bashrc": func(ctx context.Context) error {
			counter.inc()
			_, err := fsMgr.WriteWithBackup(live, []byte("new"), 0o644)
			return err
		},
	}

	h := startConsole(t, []entity.Diagnostic{repairErr, manual}, fsMgr, repairs)

	// Audit populates diagnostics.
	code, body := h.do(t, http.MethodPost, "/api/audit", nil, map[string]string{"csrf": "1"})
	if code != http.StatusOK {
		t.Fatalf("POST /api/audit = %d, want 200 (%v)", code, body)
	}
	if diags, ok := body["diagnostics"].([]any); !ok || len(diags) != 2 {
		t.Fatalf("audit diagnostics = %v, want 2", body["diagnostics"])
	}
	if auditing, ok := body["auditing"].(bool); !ok || auditing {
		t.Fatalf("audit auditing = %v, want false", body["auditing"])
	}

	// Preview lists only actionable commands.
	code, body = h.do(t, http.MethodPost, "/api/preview", map[string]any{"codes": []string{"shell.bashrc", "worktree.prunable"}}, map[string]string{"csrf": "1"})
	if code != http.StatusOK {
		t.Fatalf("POST /api/preview = %d, want 200 (%v)", code, body)
	}
	cmds, _ := body["commands"].([]any)
	if len(cmds) != 1 || cmds[0] != "$ envctl run shell" {
		t.Fatalf("preview commands = %v, want [$ envctl run shell]", body["commands"])
	}

	// Manual code is refused by apply.
	code, _ = h.do(t, http.MethodPost, "/api/apply", map[string]any{"codes": []string{"worktree.prunable"}, "undo_seconds": 0}, map[string]string{"csrf": "1"})
	if code != http.StatusBadRequest {
		t.Fatalf("apply manual code = %d, want 400", code)
	}
	if counter.get() != 0 {
		t.Fatalf("repair ran %d times for manual code, want 0", counter.get())
	}

	// Apply with undo window, then undo before it expires -> undone, no repair.
	applyDone := make(chan map[string]any, 1)
	go func() {
		_, out := h.do(t, http.MethodPost, "/api/apply", map[string]any{"codes": []string{"shell.bashrc"}, "undo_seconds": 5}, map[string]string{"csrf": "1"})
		applyDone <- out
	}()
	undone := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		codeU, bodyU := h.do(t, http.MethodPost, "/api/undo", nil, map[string]string{"csrf": "1"})
		if codeU == http.StatusOK {
			if v, _ := bodyU["undone"].(bool); v {
				undone = true
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !undone {
		t.Fatal("POST /api/undo never reported undone=true")
	}
	select {
	case out := <-applyDone:
		if out["status"] != "undone" {
			t.Fatalf("apply after undo status = %v, want undone", out["status"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("apply request did not return after undo")
	}
	if counter.get() != 0 {
		t.Fatalf("repair ran %d times after undo, want 0", counter.get())
	}

	// Apply with no undo window -> applied, repair ran once, backups recorded.
	code, body = h.do(t, http.MethodPost, "/api/apply", map[string]any{"codes": []string{"shell.bashrc"}, "undo_seconds": 0}, map[string]string{"csrf": "1"})
	if code != http.StatusOK {
		t.Fatalf("POST /api/apply = %d, want 200 (%v)", code, body)
	}
	if body["status"] != "applied" {
		t.Fatalf("apply status = %v, want applied", body["status"])
	}
	if counter.get() != 1 {
		t.Fatalf("repair calls = %d, want 1", counter.get())
	}
	backups, _ := body["backups"].([]any)
	if len(backups) != 1 {
		t.Fatalf("apply backups = %v, want 1", body["backups"])
	}
	backupPath, _ := backups[0].(string)

	// Console snapshot mirrors diagnostics and backups.
	code, body = h.do(t, http.MethodGet, "/api/console", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/console = %d, want 200", code)
	}
	if diags, _ := body["diagnostics"].([]any); len(diags) != 2 {
		t.Fatalf("console diagnostics = %v, want 2", body["diagnostics"])
	}

	// Restore backup -> live file goes back to "old", new backup of "new" created.
	code, body = h.do(t, http.MethodPost, "/api/backups/restore", map[string]any{"path": backupPath}, map[string]string{"csrf": "1"})
	if code != http.StatusOK {
		t.Fatalf("POST /api/backups/restore = %d, want 200 (%v)", code, body)
	}
	gotLive, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("read live: %v", err)
	}
	if string(gotLive) != "old" {
		t.Fatalf("live content after restore = %q, want old", gotLive)
	}
	// Invalid backup path -> 400.
	code, _ = h.do(t, http.MethodPost, "/api/backups/restore", map[string]any{"path": live}, map[string]string{"csrf": "1"})
	if code != http.StatusBadRequest {
		t.Fatalf("restore non-backup = %d, want 400", code)
	}
}

func TestConsoleOptimizationCatalogAndRun(t *testing.T) {
	calls := 0
	h := startConsoleWith(t, nil, nil, nil, func(uc *usecase.UIConsoleUseCase) {
		uc.SetOptimizations([]usecase.OptimizationOption{
			{ID: "cleanup", Group: "cleanup", Title: "Limpeza", Description: "d", Command: "envctl run cleanup", Risk: "low", Available: true},
			{ID: "linux.performance", Group: "optimization", Title: "Performance", Description: "p", Command: "envctl run performance", Risk: "medium", Available: false, UnavailableReason: "needs Ubuntu >= 24.04"},
		}, map[string]usecase.OptimizationExecutor{
			"cleanup": func(ctx context.Context) error { calls++; return nil },
		}, "linux · ubuntu 26.04")
	})

	code, body := h.do(t, http.MethodGet, "/api/optimizations", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/optimizations = %d, want 200", code)
	}
	if body["platform"] != "linux · ubuntu 26.04" {
		t.Fatalf("platform = %v, want linux · ubuntu 26.04", body["platform"])
	}
	opts, _ := body["optimizations"].([]any)
	if len(opts) != 2 {
		t.Fatalf("optimizations = %v, want 2 items", body["optimizations"])
	}

	// Unavailable option is refused.
	code, _ = h.do(t, http.MethodPost, "/api/optimizations/run", map[string]any{"id": "linux.performance"}, map[string]string{"csrf": "1"})
	if code != http.StatusBadRequest {
		t.Fatalf("run unavailable optimization = %d, want 400", code)
	}
	// Unknown option is refused.
	code, _ = h.do(t, http.MethodPost, "/api/optimizations/run", map[string]any{"id": "nope"}, map[string]string{"csrf": "1"})
	if code != http.StatusBadRequest {
		t.Fatalf("run unknown optimization = %d, want 400", code)
	}
	// State-changing endpoint requires CSRF (security middleware).
	code, _ = h.do(t, http.MethodPost, "/api/optimizations/run", map[string]any{"id": "cleanup"}, nil)
	if code != http.StatusForbidden {
		t.Fatalf("run optimization without CSRF = %d, want 403", code)
	}
	code, body = h.do(t, http.MethodPost, "/api/optimizations/run", map[string]any{"id": "cleanup"}, map[string]string{"csrf": "1"})
	if code != http.StatusOK || body["status"] != "applied" {
		t.Fatalf("run cleanup = %d %v, want 200 applied", code, body)
	}
	if calls != 1 {
		t.Fatalf("cleanup runner calls = %d, want 1", calls)
	}

	// /api/console also carries catalog + platform for initial load.
	code, body = h.do(t, http.MethodGet, "/api/console", nil, nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/console = %d, want 200", code)
	}
	if body["platform"] != "linux · ubuntu 26.04" {
		t.Fatalf("console platform = %v, want linux · ubuntu 26.04", body["platform"])
	}
	if opts, _ := body["optimizations"].([]any); len(opts) != 2 {
		t.Fatalf("console optimizations = %v, want 2", body["optimizations"])
	}
}

var _ repository.ProgressReporter = (*Server)(nil)
