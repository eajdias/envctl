package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/spf13/pflag"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/infra/uiweb"
	"github.com/eajdias/envctl/internal/usecase"
)

func testUIAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<script src="/app.js"></script>`)},
		"app.css":    &fstest.MapFile{Data: []byte("body{}")},
		"app.js":     &fstest.MapFile{Data: []byte("console.log('ok');")},
	}
}

func withTestAppCtx(t *testing.T) {
	t.Helper()
	prev := appCtx
	appCtx = &AppContext{FSManager: filesystem.NewFileSystemManager()}
	t.Cleanup(func() { appCtx = prev })
}

func withUIFlags(t *testing.T, ui, noOpen bool) {
	t.Helper()
	prevUI, prevNoOpen := uiFlag, uiNoOpen
	uiFlag, uiNoOpen = ui, noOpen
	t.Cleanup(func() { uiFlag, uiNoOpen = prevUI, prevNoOpen })
}

type fakeCLIAudit struct {
	report *usecase.AuditReport
	once   sync.Once
	start  chan struct{}
}

func (f *fakeCLIAudit) Execute(ctx context.Context) (*usecase.AuditReport, error) {
	f.once.Do(func() {
		if f.start != nil {
			close(f.start)
		}
	})
	return f.report, nil
}

func TestUIRequestedMatrix(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name        string
		flagUI      bool
		flagNoOpen  bool
		env         map[string]string
		headless    bool
		wantEnabled bool
		wantNoOpen  bool
	}{
		{"default off", false, false, nil, false, false, false},
		{"flag --ui", true, false, nil, true, true, false},
		{"flag --ui-no-open implies enabled", false, true, nil, false, true, true},
		{"both flags", true, true, nil, false, true, true},
		{"env on even headless", false, false, map[string]string{"ENVCTL_UI": "on"}, true, true, false},
		{"env auto on GUI", false, false, map[string]string{"ENVCTL_UI": "auto"}, false, true, false},
		{"env auto headless stays CLI", false, false, map[string]string{"ENVCTL_UI": "auto"}, true, false, false},
		{"env off", false, false, map[string]string{"ENVCTL_UI": "off"}, false, false, false},
		{"flag wins over env off", true, false, map[string]string{"ENVCTL_UI": "off"}, false, true, false},
		{"env case and spaces", false, false, map[string]string{"ENVCTL_UI": "  ON "}, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enabled, noOpen := uiRequested(tc.flagUI, tc.flagNoOpen, env(tc.env), tc.headless)
			if enabled != tc.wantEnabled || noOpen != tc.wantNoOpen {
				t.Fatalf("uiRequested = (%v,%v), want (%v,%v)", enabled, noOpen, tc.wantEnabled, tc.wantNoOpen)
			}
		})
	}
}

func TestRegisterUIFlagsExistsWithFalseDefaults(t *testing.T) {
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	registerUIFlags(fs)
	for _, name := range []string{"ui", "ui-no-open"} {
		fl := fs.Lookup(name)
		if fl == nil {
			t.Fatalf("flag --%s not registered", name)
		}
		if fl.DefValue != "false" {
			t.Fatalf("flag --%s default = %q, want false", name, fl.DefValue)
		}
	}
}

func TestStartConsoleServerHeadlessPrintsForwardAndShutsDownOnCancel(t *testing.T) {
	withTestAppCtx(t)
	var out bytes.Buffer
	var captured *uiweb.Server
	rt := uiRuntime{
		assets:   testUIAssets(),
		out:      &out,
		headless: func() bool { return true },
		open: func(string) error {
			t.Error("OpenBrowser must not be called in headless mode")
			return nil
		},
		newSrv:   uiweb.NewServer,
		repairs:  map[string]func(context.Context) error{},
		onServer: func(s *uiweb.Server) { captured = s },
	}
	ctx, cancel := context.WithCancel(context.Background())
	sess, err := startConsoleServer(ctx, rt, false)
	if err != nil {
		t.Fatalf("startConsoleServer: %v", err)
	}
	if captured == nil || captured.Port() <= 0 {
		t.Fatal("server was not created with a loopback port")
	}
	text := out.String()
	for _, want := range []string{"ssh -L ", "/login?code=", "Ctrl-C"} {
		if !strings.Contains(text, want) {
			t.Fatalf("headless output %q missing %q", text, want)
		}
	}
	cancel()
	select {
	case err := <-sess.errCh:
		if err != nil {
			t.Fatalf("Serve returned %v on cancel, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not stop after cancel")
	}
}

func TestStartConsoleServerNoOpenPrintsURLWithoutOpening(t *testing.T) {
	withTestAppCtx(t)
	var out bytes.Buffer
	var captured *uiweb.Server
	rt := uiRuntime{
		assets:   testUIAssets(),
		out:      &out,
		headless: func() bool { return false },
		open: func(string) error {
			t.Error("open must not be called with --ui-no-open")
			return nil
		},
		newSrv:   uiweb.NewServer,
		repairs:  map[string]func(context.Context) error{},
		onServer: func(s *uiweb.Server) { captured = s },
	}
	ctx, cancel := context.WithCancel(context.Background())
	sess, err := startConsoleServer(ctx, rt, true)
	if err != nil {
		t.Fatalf("startConsoleServer: %v", err)
	}
	defer cancel()
	text := out.String()
	if !strings.Contains(text, "UI disponível em: http://127.0.0.1:") {
		t.Fatalf("no-open output %q missing URL line", text)
	}
	if !strings.Contains(text, captured.SigninURL()) {
		t.Fatalf("no-open output %q missing one-time URL", text)
	}
	if strings.Contains(text, "ssh -L ") {
		t.Fatalf("no-open GUI output should not print ssh forward: %q", text)
	}
	cancel()
	<-sess.errCh
}

func TestStartConsoleServerOpensBrowserWhenGUIAndFallsBackOnError(t *testing.T) {
	withTestAppCtx(t)
	for _, openErr := range []error{nil, errors.New("no browser")} {
		name := "open ok"
		if openErr != nil {
			name = "open fails -> forward hint fallback"
		}
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			var opened string
			var captured *uiweb.Server
			rt := uiRuntime{
				assets:   testUIAssets(),
				out:      &out,
				headless: func() bool { return false },
				open: func(url string) error {
					opened = url
					return openErr
				},
				newSrv:   uiweb.NewServer,
				repairs:  map[string]func(context.Context) error{},
				onServer: func(s *uiweb.Server) { captured = s },
			}
			ctx, cancel := context.WithCancel(context.Background())
			sess, err := startConsoleServer(ctx, rt, false)
			if err != nil {
				t.Fatalf("startConsoleServer: %v", err)
			}
			defer func() {
				cancel()
				<-sess.errCh
			}()
			if opened != captured.SigninURL() {
				t.Fatalf("opened URL = %q, want %q", opened, captured.SigninURL())
			}
			text := out.String()
			if !strings.Contains(text, "Abrindo UI em: http://127.0.0.1:") {
				t.Fatalf("output %q missing opening line", text)
			}
			if openErr != nil && !strings.Contains(text, "ssh -L ") {
				t.Fatalf("fallback output %q missing ssh -L hint", text)
			}
		})
	}
}

func TestRunDoctorWithUIRunsAuditAndStopsOnCancel(t *testing.T) {
	withTestAppCtx(t)
	audit := &fakeCLIAudit{
		report: &usecase.AuditReport{Diagnostics: []entity.Diagnostic{
			entity.OK("System", "PATH", "ok").WithCode("system.path"),
		}},
		start: make(chan struct{}),
	}
	var out bytes.Buffer
	rt := uiRuntime{
		assets:   testUIAssets(),
		out:      &out,
		headless: func() bool { return true },
		open:     func(string) error { return nil },
		newSrv:   uiweb.NewServer,
		audit:    audit,
		repairs:  map[string]func(context.Context) error{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- runDoctorWithUI(ctx, rt, false) }()

	select {
	case <-audit.start:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("audit was not executed by doctor --ui")
	}
	if !strings.Contains(out.String(), "ssh -L ") {
		t.Fatalf("doctor --ui headless output missing forward hint: %q", out.String())
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runDoctorWithUI returned %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runDoctorWithUI did not stop on cancel")
	}
}

func TestRunMaybeUIWithoutFlagPreservesBehavior(t *testing.T) {
	withUIFlags(t, false, false)
	t.Setenv("ENVCTL_UI", "")
	var out bytes.Buffer
	rt := uiRuntime{assets: testUIAssets(), out: &out, headless: func() bool { return true }}
	calls := 0
	err := runMaybeUI(context.Background(), rt, "providers", false, func() error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("runMaybeUI without flag returned %v", err)
	}
	if calls != 1 {
		t.Fatalf("work called %d times, want 1", calls)
	}
	if out.Len() != 0 {
		t.Fatalf("runMaybeUI without flag wrote %q, want silence", out.String())
	}
}

func TestRunMaybeUIPublishesOutcomeAndWaitsForCancel(t *testing.T) {
	withTestAppCtx(t)
	cases := []struct {
		name    string
		dry     bool
		wantOut string
	}{
		{"normal run -> changed", false, "changed"},
		{"dry run -> skipped", true, "skipped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withUIFlags(t, true, false)
			t.Setenv("ENVCTL_UI", "")
			var out bytes.Buffer
			var captured *uiweb.Server
			rt := uiRuntime{
				assets:   testUIAssets(),
				out:      &out,
				headless: func() bool { return true },
				open:     func(string) error { return nil },
				newSrv:   uiweb.NewServer,
				repairs:  map[string]func(context.Context) error{},
				onServer: func(s *uiweb.Server) { captured = s },
			}
			ctx, cancel := context.WithCancel(context.Background())
			errCh := make(chan error, 1)
			go func() {
				errCh <- runMaybeUI(ctx, rt, "providers", tc.dry, func() error { return nil })
			}()

			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if captured != nil && hasOutcome(captured.History(), tc.wantOut) {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if captured == nil {
				cancel()
				t.Fatal("server was not started")
			}
			if !hasOutcome(captured.History(), tc.wantOut) {
				cancel()
				t.Fatalf("history %+v missing outcome %q", captured.History(), tc.wantOut)
			}
			if !strings.Contains(out.String(), "/login?code=") {
				cancel()
				t.Fatalf("output missing one-time URL: %q", out.String())
			}
			cancel()
			select {
			case err := <-errCh:
				if err != nil {
					t.Fatalf("runMaybeUI returned %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("runMaybeUI did not stop on cancel")
			}
		})
	}
}

func TestRunMaybeUIPropagatesWorkError(t *testing.T) {
	withTestAppCtx(t)
	withUIFlags(t, true, false)
	t.Setenv("ENVCTL_UI", "")
	var out bytes.Buffer
	rt := uiRuntime{
		assets:   testUIAssets(),
		out:      &out,
		headless: func() bool { return true },
		open:     func(string) error { return nil },
		newSrv:   uiweb.NewServer,
		repairs:  map[string]func(context.Context) error{},
	}
	wantErr := errors.New("boom")
	err := runMaybeUI(context.Background(), rt, "providers", false, func() error { return wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("runMaybeUI error = %v, want %v", err, wantErr)
	}
}

func hasOutcome(events []repository.ProgressEvent, outcome string) bool {
	for _, ev := range events {
		if ev.Type == repository.EventOutcome && ev.Outcome == outcome {
			return true
		}
	}
	return false
}
