package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/pflag"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/filesystem"
	"github.com/eajdias/envctl/internal/infra/uiweb"
	"github.com/eajdias/envctl/internal/usecase"
)

var (
	uiFlag   bool
	uiNoOpen bool
)

func registerUIFlags(fs *pflag.FlagSet) {
	fs.BoolVar(&uiFlag, "ui", false, "Open an interactive local web console for this command (opt-in; ENVCTL_UI=auto|on|off)")
	fs.BoolVar(&uiNoOpen, "ui-no-open", false, "With --ui, print the one-time URL/SSH forward instead of opening the browser")
}

// uiRuntime bundles the seams the console command needs so tests can avoid
// touching the network broker, the host browser or the embedded FS.
type uiRuntime struct {
	assets   fs.FS
	out      io.Writer
	open     func(string) error
	headless func() bool
	newSrv   func(uiweb.Policy, fs.FS) (*uiweb.Server, error)
	audit    usecase.AuditExecutor
	repairs  map[string]func(context.Context) error
	onServer func(*uiweb.Server)
}

func defaultUIRuntime() uiRuntime {
	var assets fs.FS
	if appCtx != nil && appCtx.EmbeddedFS != nil {
		if sub, err := fs.Sub(appCtx.EmbeddedFS, "configs/web"); err == nil {
			assets = sub
		}
	}
	rt := uiRuntime{
		assets:   assets,
		out:      os.Stdout,
		open:     uiweb.OpenBrowser,
		headless: uiweb.Headless,
		newSrv:   uiweb.NewServer,
	}
	if appCtx != nil {
		rt.audit = appCtx.DoctorAuditUC
		rt.repairs = appCtx.consoleRepairs()
	}
	return rt
}

// uiRequested decides whether an invocation should start the web console.
// --ui/--ui-no-open win over ENVCTL_UI; ENVCTL_UI=auto only enables the UI
// when a graphical interactive session is available.
func uiRequested(flagUI, flagNoOpen bool, getenv func(string) string, headless bool) (enabled bool, noOpen bool) {
	if flagUI || flagNoOpen {
		return true, flagNoOpen
	}
	switch strings.ToLower(strings.TrimSpace(getenv("ENVCTL_UI"))) {
	case "on":
		return true, false
	case "auto":
		if headless {
			return false, false
		}
		return true, false
	default:
		return false, false
	}
}

// consoleRepairs maps stable diagnostic codes to the existing idempotent
// provisioning usecases (the same ones `envctl run <subsystem>` uses). The UI
// never invents a repair path: codes without an entry stay manual.
func (a *AppContext) consoleRepairs() map[string]func(context.Context) error {
	if a == nil {
		return nil
	}
	repairs := make(map[string]func(context.Context) error)
	if a.ProvisionShellUC != nil {
		shell := func(c context.Context) error {
			_, err := a.ProvisionShellUC.Execute(c)
			return err
		}
		for _, code := range []string{"shell.bashrc", "shell.configs", "shell.env", "shell.directories"} {
			repairs[code] = shell
		}
	}
	if a.ProvisionSkillsUC != nil {
		repairs["skills.frontmatter"] = func(c context.Context) error {
			_, _, _, err := a.ProvisionSkillsUC.Execute(c, "")
			return err
		}
	}
	if a.ProvisionProvidersUC != nil {
		repairs["providers.cli"] = func(c context.Context) error {
			_, err := a.ProvisionProvidersUC.Execute(c)
			return err
		}
	}
	if a.ProvisionPkgsUC != nil {
		pkgTypes := map[string]entity.PackageType{
			"packages.winget": entity.PackageTypeWinget,
			"packages.apt":    entity.PackageTypeApt,
			"packages.pacman": entity.PackageTypePacman,
			"packages.paru":   entity.PackageTypeParu,
			"packages.npm":    entity.PackageTypeNpm,
			"packages.pip":    entity.PackageTypePip,
		}
		for code, pkgType := range pkgTypes {
			pt := pkgType
			repairs[code] = func(c context.Context) error {
				_, err := a.ProvisionPkgsUC.Execute(c, pt, nil)
				return err
			}
		}
	}
	// Command keys let diagnostics whose FixHint is prose ("run 'envctl run
	// shell' to ...") resolve to the same subsystem closure after the audit
	// normalizes PrimaryAction.
	alias := map[string]string{
		"envctl run shell":     "shell.configs",
		"envctl run skills":    "skills.frontmatter",
		"envctl run providers": "providers.cli",
		"envctl run winget":    "packages.winget",
		"envctl run apt":       "packages.apt",
		"envctl run pacman":    "packages.pacman",
		"envctl run paru":      "packages.paru",
		"envctl run npm":       "packages.npm",
		"envctl run pip":       "packages.pip",
	}
	for cmd, code := range alias {
		if fn, ok := repairs[code]; ok {
			repairs[cmd] = fn
		}
	}
	return repairs
}

type consoleSession struct {
	srv   *uiweb.Server
	uc    *usecase.UIConsoleUseCase
	errCh <-chan error
}

func startConsoleServer(ctx context.Context, rt uiRuntime, noOpen bool) (*consoleSession, error) {
	if rt.assets == nil {
		return nil, errors.New("ui: web assets unavailable")
	}
	if rt.out == nil {
		rt.out = os.Stdout
	}
	if rt.newSrv == nil {
		rt.newSrv = uiweb.NewServer
	}
	if rt.headless == nil {
		rt.headless = uiweb.Headless
	}
	if rt.open == nil {
		rt.open = uiweb.OpenBrowser
	}

	srv, err := rt.newSrv(uiweb.Policy{}, rt.assets)
	if err != nil {
		return nil, err
	}
	if rt.onServer != nil {
		rt.onServer(srv)
	}
	audit := rt.audit
	if audit == nil && appCtx != nil {
		audit = appCtx.DoctorAuditUC
	}
	repairs := rt.repairs
	if repairs == nil && appCtx != nil {
		repairs = appCtx.consoleRepairs()
	}
	uc := usecase.NewUIConsoleUseCase(audit, appCtxFSManager(), srv, repairs)
	if appCtx != nil && appCtx.ManifestRepo != nil {
		if opts, runners, label := appCtx.consoleOptimizations(); len(opts) > 0 {
			uc.SetOptimizations(opts, runners, label)
		}
	}
	uiweb.RegisterConsoleHandlers(srv, uc)

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx) }()

	url := srv.SigninURL()
	switch {
	case rt.headless():
		fmt.Fprintln(rt.out, uiweb.ForwardHint(url))
	case noOpen:
		fmt.Fprintf(rt.out, "UI disponível em: %s\n", url)
	default:
		fmt.Fprintf(rt.out, "Abrindo UI em: %s\n", url)
		if err := rt.open(url); err != nil {
			fmt.Fprintln(rt.out, uiweb.ForwardHint(url))
		}
	}
	fmt.Fprintln(rt.out, "Pressione Ctrl-C para encerrar a janela.")

	return &consoleSession{srv: srv, uc: uc, errCh: errCh}, nil
}

func appCtxFSManager() *filesystem.FileSystemManager {
	if appCtx == nil {
		return nil
	}
	return appCtx.FSManager
}

// waitConsole blocks until the context is cancelled or the HTTP server fails.
func waitConsole(ctx context.Context, sess *consoleSession) error {
	select {
	case <-ctx.Done():
		<-sess.errCh
		return nil
	case err := <-sess.errCh:
		return err
	}
}

// runDoctorWithUI starts the console, runs the read-only audit, and keeps the
// window alive until Ctrl-C/SIGINT or server failure.
func runDoctorWithUI(ctx context.Context, rt uiRuntime, noOpen bool) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	sess, err := startConsoleServer(ctx, rt, noOpen)
	if err != nil {
		return err
	}
	if _, err := sess.uc.Audit(ctx); err != nil {
		return err
	}
	if appCtx != nil && appCtx.DoctorAuditUC != nil {
		if path := appCtx.DoctorAuditUC.LastSnapshotPath(); path != "" {
			fmt.Fprintf(rt.out, "Auditoria salva em: %s\n", path)
		}
	}
	return waitConsole(ctx, sess)
}

// runMaybeUI wraps a `run <target>` command: when the console is requested it
// starts the server, publishes step/outcome/done events around the existing
// execution and keeps the window open until Ctrl-C. Without --ui it simply
// runs fn, preserving the CLI byte-for-byte.
func runMaybeUI(ctx context.Context, rt uiRuntime, target string, dry bool, fn func() error) error {
	enabled, noOpen := uiRequested(uiFlag, uiNoOpen, os.Getenv, rt.headless())
	if !enabled {
		return fn()
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	sess, err := startConsoleServer(ctx, rt, noOpen)
	if err != nil {
		return err
	}
	command := "run " + target
	sess.srv.Publish(repository.ProgressEvent{Type: repository.EventStep, Command: command, Step: target, Current: 0, Total: 1})
	runErr := fn()
	outcome := "changed"
	message := ""
	if runErr != nil {
		outcome = "failed"
		message = runErr.Error()
	} else if dry {
		outcome = "skipped"
	}
	sess.srv.Publish(repository.ProgressEvent{Type: repository.EventOutcome, Command: command, Step: target, Outcome: outcome, Message: message})
	sess.srv.Publish(repository.ProgressEvent{Type: repository.EventDone, Command: command, Message: outcome})
	if runErr != nil {
		stop()
		<-sess.errCh
		return runErr
	}
	fmt.Fprintln(rt.out, "Execução concluída. Pressione Ctrl-C para encerrar a janela.")
	return waitConsole(ctx, sess)
}
