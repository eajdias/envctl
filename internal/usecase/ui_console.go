package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

// ErrApplyCancelled is returned when the operator cancels an application during
// the undo window.
var ErrApplyCancelled = errors.New("ui console: apply cancelled")

var backupSuffixRE = regexp.MustCompile(`\.bak\.\d{8}-\d{6}(-\d+)?$`)

// AuditExecutor runs the read-only environment audit.
type AuditExecutor interface {
	Execute(ctx context.Context) (*AuditReport, error)
}

// UIConsoleUseCase drives the local web console: it runs the same audit and
// repair usecases as the CLI, publishing progress events and requiring an
// explicit check-mode approval plus an undo window before any repair runs.
type UIConsoleUseCase struct {
	audit    AuditExecutor
	fs       *filesystem.FileSystemManager
	reporter repository.ProgressReporter
	repairs  map[string]func(context.Context) error

	mu                  sync.Mutex
	diagnostics         []entity.Diagnostic
	backups             []string
	auditing            bool
	pendingCancel       context.CancelFunc
	optimizations       []OptimizationOption
	optimizationRunners map[string]OptimizationExecutor
	optimizationRunning bool
	platformLabel       string
}

// diagnosticObserver is optionally implemented by an AuditExecutor that can
// stream each diagnostic as its check completes (DoctorAuditUseCase does).
type diagnosticObserver interface {
	SetDiagnosticObserver(func(entity.Diagnostic))
}

// NewUIConsoleUseCase wires the audit, filesystem, event reporter and the
// diagnostic-code -> repair closures (the existing idempotent usecases).
func NewUIConsoleUseCase(
	audit AuditExecutor,
	fs *filesystem.FileSystemManager,
	reporter repository.ProgressReporter,
	repairs map[string]func(context.Context) error,
) *UIConsoleUseCase {
	if reporter == nil {
		reporter = repository.NoopReporter{}
	}
	copied := make(map[string]func(context.Context) error, len(repairs))
	for k, v := range repairs {
		copied[k] = v
	}
	return &UIConsoleUseCase{
		audit:    audit,
		fs:       fs,
		reporter: reporter,
		repairs:  copied,
	}
}

func (uc *UIConsoleUseCase) emit(ev repository.ProgressEvent) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if uc.reporter != nil {
		uc.reporter.Report(ev)
	}
}

// Auditing reports whether an audit is currently running.
func (uc *UIConsoleUseCase) Auditing() bool {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return uc.auditing
}

// Audit runs the read-only audit, suppresses diagnostics whose dependency is
// present, stores the resulting list and publishes events. When the executor
// supports streaming (DoctorAuditUseCase), each diagnostic is emitted and
// stored as soon as its check finishes so the UI shows live progress.
func (uc *UIConsoleUseCase) Audit(ctx context.Context) (*AuditReport, error) {
	uc.emit(repository.ProgressEvent{Type: repository.EventAuditStart, Command: "doctor"})
	if uc.audit == nil {
		return nil, errors.New("ui console: audit executor unavailable")
	}
	uc.mu.Lock()
	uc.auditing = true
	uc.diagnostics = nil
	uc.mu.Unlock()

	streaming := false
	var observer diagnosticObserver
	if obs, ok := uc.audit.(diagnosticObserver); ok {
		streaming = true
		observer = obs
		obs.SetDiagnosticObserver(func(d entity.Diagnostic) {
			nd := normalizeDiagnostic(d)
			uc.mu.Lock()
			uc.diagnostics = append(uc.diagnostics, nd)
			uc.mu.Unlock()
			ev := nd
			uc.emit(repository.ProgressEvent{Type: repository.EventDiagnostic, Diagnostic: &ev})
		})
	}

	report, err := uc.audit.Execute(ctx)
	if streaming {
		observer.SetDiagnosticObserver(nil)
	}
	if err != nil {
		uc.mu.Lock()
		uc.auditing = false
		uc.mu.Unlock()
		uc.emit(repository.ProgressEvent{Type: repository.EventAuditDone, Command: "doctor", Outcome: "failed", Message: err.Error()})
		return nil, err
	}
	if report == nil {
		uc.mu.Lock()
		uc.auditing = false
		uc.mu.Unlock()
		uc.emit(repository.ProgressEvent{Type: repository.EventAuditDone, Command: "doctor", Outcome: "failed", Message: "nil report"})
		return nil, errors.New("ui console: audit returned a nil report")
	}

	if streaming {
		uc.mu.Lock()
		final := entity.SuppressDependents(uc.diagnostics)
		uc.diagnostics = append([]entity.Diagnostic(nil), final...)
		uc.auditing = false
		uc.mu.Unlock()
		uc.emit(repository.ProgressEvent{Type: repository.EventAuditDone, Command: "doctor", Outcome: "ok", Current: len(final), Total: len(final), Message: "audit complete"})
		return report, nil
	}

	diags := entity.SuppressDependents(report.Diagnostics)
	for i := range diags {
		diags[i] = normalizeDiagnostic(diags[i])
	}
	uc.mu.Lock()
	uc.diagnostics = append([]entity.Diagnostic(nil), diags...)
	uc.auditing = false
	uc.mu.Unlock()
	for i := range diags {
		d := diags[i]
		uc.emit(repository.ProgressEvent{Type: repository.EventDiagnostic, Diagnostic: &d})
	}
	uc.emit(repository.ProgressEvent{Type: repository.EventAuditDone, Command: "doctor", Outcome: "ok", Current: len(diags), Total: len(diags), Message: "audit complete"})
	return report, nil
}

// normalizeDiagnostic fills the structured fields for diagnostics emitted
// before the doctor audit adopted codes: a stable Code is derived from
// System+Target, and a simple "envctl run <subsystem>" hint becomes the
// PrimaryAction. Manual/flag-bearing hints (e.g. "run desktop --profile ...")
// stay advisory, and INFO items never acquire a PrimaryAction.
func normalizeDiagnostic(d entity.Diagnostic) entity.Diagnostic {
	if d.Code == "" {
		d.Code = slugCode(d.System, d.Target)
	}
	if d.PrimaryAction == "" && d.Category != entity.DiagInfo && d.FixHint != "" {
		if cmd, ok := extractRunCommand(d.FixHint); ok {
			d.PrimaryAction = cmd
		}
	}
	return d
}

func slugCode(system, target string) string {
	parts := []string{}
	for _, raw := range []string{system, target} {
		var b strings.Builder
		lastDash := false
		for _, r := range strings.ToLower(raw) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
				lastDash = false
			} else if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		slug := strings.Trim(b.String(), "-")
		if slug != "" {
			parts = append(parts, slug)
		}
	}
	if len(parts) == 0 {
		return "diag.unknown"
	}
	return "diag." + strings.Join(parts, ".")
}

func extractRunCommand(hint string) (string, bool) {
	const prefix = "envctl run "
	search := 0
	for {
		rel := strings.Index(hint[search:], prefix)
		if rel < 0 {
			return "", false
		}
		start := search + rel + len(prefix)
		rest := hint[start:]
		end := 0
		for end < len(rest) && (isTokenChar(rest[end])) {
			end++
		}
		if end > 0 {
			var next byte
			if end < len(rest) {
				next = rest[end]
			}
			tail := strings.TrimLeft(rest[end:], " \t")
			hasFlags := strings.HasPrefix(tail, "-")
			switch next {
			case 0, '\'', '`', '"', ')', ';', ',', '.', ' ', '\t':
				if !hasFlags {
					return "envctl run " + rest[:end], true
				}
			}
		}
		search = start
	}
}

func isTokenChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-'
}

// Diagnostics returns a copy of the latest audit diagnostics.
func (uc *UIConsoleUseCase) Diagnostics() []entity.Diagnostic {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return append([]entity.Diagnostic(nil), uc.diagnostics...)
}

// Backups returns a copy of the backup paths recorded in this session.
func (uc *UIConsoleUseCase) Backups() []string {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return append([]string(nil), uc.backups...)
}

// PreviewCommands returns the exact "$ envctl ..." commands for the actionable
// codes requested, deduplicated in first-seen order. Manual or unregistered
// codes are omitted so the check-mode sheet never lists something that cannot run.
func (uc *UIConsoleUseCase) PreviewCommands(codes []string) []string {
	uc.mu.Lock()
	index := make(map[string]entity.Diagnostic, len(uc.diagnostics))
	for _, d := range uc.diagnostics {
		if d.Code != "" {
			index[d.Code] = d
		}
	}
	uc.mu.Unlock()

	seen := make(map[string]struct{}, len(codes))
	commands := make([]string, 0, len(codes))
	for _, code := range codes {
		d, ok := index[code]
		if !ok || strings.TrimSpace(d.PrimaryAction) == "" {
			continue
		}
		if _, ok := uc.repairFor(d); !ok {
			continue
		}
		cmd := "$ " + d.PrimaryAction
		if _, dup := seen[cmd]; dup {
			continue
		}
		seen[cmd] = struct{}{}
		commands = append(commands, cmd)
	}
	return commands
}

// repairFor resolves the repair closure by diagnostic code first, then by the
// exact PrimaryAction command (so prose-derived actions map to subsystem keys).
func (uc *UIConsoleUseCase) repairFor(d entity.Diagnostic) (func(context.Context) error, bool) {
	if d.Code != "" {
		if fn, ok := uc.repairs[d.Code]; ok && fn != nil {
			return fn, true
		}
	}
	if d.PrimaryAction != "" {
		if fn, ok := uc.repairs[d.PrimaryAction]; ok && fn != nil {
			return fn, true
		}
	}
	return nil, false
}

// Apply validates every requested code, waits out the undo window (cancellable
// via Undo or ctx) and only then runs each registered repair. Diagnostics
// without a PrimaryAction or without a registered repair are refused outright.
func (uc *UIConsoleUseCase) Apply(ctx context.Context, codes []string, undoWindow time.Duration) ([]repository.ProgressEvent, error) {
	if len(codes) == 0 {
		return nil, errors.New("ui console: no codes to apply")
	}

	uc.mu.Lock()
	index := make(map[string]entity.Diagnostic, len(uc.diagnostics))
	for _, d := range uc.diagnostics {
		if d.Code != "" {
			index[d.Code] = d
		}
	}
	fns := make([]func(context.Context) error, 0, len(codes))
	names := make([]string, 0, len(codes))
	for _, code := range codes {
		d, ok := index[code]
		if !ok {
			uc.mu.Unlock()
			return nil, fmt.Errorf("ui console: unknown diagnostic code %q", code)
		}
		if strings.TrimSpace(d.PrimaryAction) == "" {
			uc.mu.Unlock()
			return nil, fmt.Errorf("ui console: diagnostic %q is manual and cannot be auto-applied", code)
		}
		fn, ok := uc.repairFor(d)
		if !ok {
			uc.mu.Unlock()
			return nil, fmt.Errorf("ui console: no repair registered for %q", code)
		}
		fns = append(fns, fn)
		names = append(names, code)
	}
	uc.mu.Unlock()

	var events []repository.ProgressEvent

	if undoWindow > 0 {
		applyCtx, cancel := context.WithCancel(ctx)
		uc.setPending(cancel)
		timer := time.NewTimer(undoWindow)
		select {
		case <-applyCtx.Done():
			timer.Stop()
			cancel()
			uc.clearPending()
			ev := repository.ProgressEvent{Type: repository.EventOutcome, Outcome: "skipped", Message: "cancelled before apply"}
			uc.emit(ev)
			events = append(events, ev)
			if ctx.Err() != nil {
				return events, ctx.Err()
			}
			return events, ErrApplyCancelled
		case <-timer.C:
			cancel()
			uc.clearPending()
		}
	}

	for i, fn := range fns {
		code := names[i]
		if err := ctx.Err(); err != nil {
			ev := repository.ProgressEvent{Type: repository.EventOutcome, Step: code, Outcome: "skipped", Message: "cancelled before step"}
			uc.emit(ev)
			events = append(events, ev)
			return events, err
		}
		if uc.fs != nil {
			_ = uc.fs.DrainBackups()
		}
		runErr := fn(ctx)
		if uc.fs != nil {
			for _, b := range uc.fs.DrainBackups() {
				uc.mu.Lock()
				uc.backups = append(uc.backups, b)
				uc.mu.Unlock()
				bev := repository.ProgressEvent{Type: repository.EventBackup, Step: code, BackupPath: b}
				uc.emit(bev)
				events = append(events, bev)
			}
		}
		if runErr != nil {
			ev := repository.ProgressEvent{Type: repository.EventOutcome, Step: code, Outcome: "failed", Message: runErr.Error()}
			uc.emit(ev)
			events = append(events, ev)
			return events, fmt.Errorf("ui console: apply %s: %w", code, runErr)
		}
		ev := repository.ProgressEvent{Type: repository.EventOutcome, Step: code, Outcome: "changed"}
		uc.emit(ev)
		events = append(events, ev)
		uc.markResolved(code)
	}
	return events, nil
}

// Undo cancels an Apply waiting in its undo window; it reports whether a
// pending apply was cancelled.
func (uc *UIConsoleUseCase) Undo() bool {
	uc.mu.Lock()
	cancel := uc.pendingCancel
	uc.pendingCancel = nil
	uc.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (uc *UIConsoleUseCase) setPending(cancel context.CancelFunc) {
	uc.mu.Lock()
	uc.pendingCancel = cancel
	uc.mu.Unlock()
}

func (uc *UIConsoleUseCase) clearPending() {
	uc.mu.Lock()
	uc.pendingCancel = nil
	uc.mu.Unlock()
}

func (uc *UIConsoleUseCase) markResolved(code string) {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	for i := range uc.diagnostics {
		if uc.diagnostics[i].Code == code {
			uc.diagnostics[i].Category = entity.DiagOK
		}
	}
}

// RestoreBackup restores a timestamped .bak.* file back to its live path,
// creating a fresh backup of the current live content via WriteWithBackup
// before writing, and emits EventBackup for that new backup.
func (uc *UIConsoleUseCase) RestoreBackup(ctx context.Context, backupPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !backupSuffixRE.MatchString(backupPath) {
		return fmt.Errorf("ui console: %q is not a timestamped backup", backupPath)
	}
	if uc.fs == nil {
		return errors.New("ui console: filesystem unavailable")
	}
	expandedBackup, err := uc.fs.ExpandUserPath(backupPath)
	if err != nil {
		return fmt.Errorf("ui console: expand backup path: %w", err)
	}
	data, err := os.ReadFile(expandedBackup)
	if err != nil {
		return fmt.Errorf("ui console: read backup %s: %w", backupPath, err)
	}
	idx := strings.LastIndex(expandedBackup, ".bak.")
	if idx <= 0 {
		return fmt.Errorf("ui console: cannot derive live path from %q", backupPath)
	}
	live := expandedBackup[:idx]
	perm := os.FileMode(0o644)
	if fi, statErr := os.Stat(live); statErr == nil {
		perm = fi.Mode().Perm()
	}
	_ = uc.fs.DrainBackups()
	if _, err := uc.fs.WriteWithBackup(live, data, perm); err != nil {
		return fmt.Errorf("ui console: restore backup %s: %w", backupPath, err)
	}
	for _, b := range uc.fs.DrainBackups() {
		uc.mu.Lock()
		uc.backups = append(uc.backups, b)
		uc.mu.Unlock()
		uc.emit(repository.ProgressEvent{Type: repository.EventBackup, Step: "restore", BackupPath: b})
	}
	return nil
}
