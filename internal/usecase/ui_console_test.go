package usecase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/infra/filesystem"
)

type fakeAuditExecutor struct {
	report *AuditReport
	err    error
	calls  int
}

func (f *fakeAuditExecutor) Execute(ctx context.Context) (*AuditReport, error) {
	f.calls++
	return f.report, f.err
}

type recordingReporter struct {
	mu     sync.Mutex
	events []repository.ProgressEvent
}

func (r *recordingReporter) Report(ev repository.ProgressEvent) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *recordingReporter) snapshot() []repository.ProgressEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]repository.ProgressEvent(nil), r.events...)
}

func newConsoleTest(t *testing.T, diags []entity.Diagnostic, repairs map[string]func(context.Context) error) (*UIConsoleUseCase, *filesystem.FileSystemManager, *recordingReporter, *fakeAuditExecutor) {
	t.Helper()
	fs := filesystem.NewFileSystemManager()
	rep := &recordingReporter{}
	audit := &fakeAuditExecutor{report: &AuditReport{Diagnostics: diags, TotalChecks: len(diags)}}
	uc := NewUIConsoleUseCase(audit, fs, rep, repairs)
	return uc, fs, rep, audit
}

func TestUIConsoleAuditEmitsDiagnosticsAndSuppressesDependents(t *testing.T) {
	root := entity.Info("Providers", "cli", "mise ausente").WithCode("providers.cli")
	downstream := entity.Warn("OpenCode", "Skills", "skill não carrega").WithCode("opencode.skills").WithDependsOn("providers.cli")
	actionable := entity.Warn("Shell", "bashrc", "shim morto", "envctl run shell").WithCode("shell.bashrc").WithPrimaryAction("envctl run shell")

	uc, _, rep, audit := newConsoleTest(t, []entity.Diagnostic{root, downstream, actionable}, nil)
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	if audit.calls != 1 {
		t.Fatalf("audit calls = %d, want 1", audit.calls)
	}
	diags := uc.Diagnostics()
	if len(diags) != 2 {
		t.Fatalf("Diagnostics() = %+v, want 2 (downstream suppressed)", diags)
	}
	events := rep.snapshot()
	if len(events) != 4 {
		t.Fatalf("events = %d, want 4 (start + 2 diagnostics + done)", len(events))
	}
	if events[0].Type != repository.EventAuditStart {
		t.Fatalf("first event = %q, want %q", events[0].Type, repository.EventAuditStart)
	}
	for _, ev := range events[1:3] {
		if ev.Type != repository.EventDiagnostic || ev.Diagnostic == nil {
			t.Fatalf("expected diagnostic event, got %+v", ev)
		}
	}
	if events[3].Type != repository.EventAuditDone || events[3].Outcome != "ok" {
		t.Fatalf("last event = %+v, want audit.done ok", events[3])
	}
	if uc.Auditing() {
		t.Fatal("Auditing() = true after Audit returned")
	}
}

type streamingAudit struct {
	observer func(entity.Diagnostic)
	started  chan struct{}
	release  chan struct{}
	diag     entity.Diagnostic
}

func (s *streamingAudit) SetDiagnosticObserver(fn func(entity.Diagnostic)) { s.observer = fn }

func (s *streamingAudit) Execute(ctx context.Context) (*AuditReport, error) {
	if s.observer != nil {
		s.observer(s.diag)
	}
	close(s.started)
	<-s.release
	return &AuditReport{Diagnostics: []entity.Diagnostic{s.diag}, TotalChecks: 1}, nil
}

func TestUIConsoleAuditStreamsDiagnosticsBeforeExecuteReturns(t *testing.T) {
	diag := entity.Warn("Shell", "bashrc", "dead shim", "run 'envctl run shell' to remove")
	audit := &streamingAudit{diag: diag, started: make(chan struct{}), release: make(chan struct{})}
	rep := &recordingReporter{}
	uc := NewUIConsoleUseCase(audit, filesystem.NewFileSystemManager(), rep, map[string]func(context.Context) error{
		"envctl run shell": func(context.Context) error { return nil },
	})

	done := make(chan error, 1)
	go func() {
		_, err := uc.Audit(context.Background())
		done <- err
	}()
	select {
	case <-audit.started:
	case <-time.After(time.Second):
		t.Fatal("audit did not start")
	}

	if !uc.Auditing() {
		t.Fatal("Auditing() = false while Execute is still running")
	}
	diags := uc.Diagnostics()
	if len(diags) != 1 || diags[0].Code == "" || diags[0].PrimaryAction != "envctl run shell" {
		t.Fatalf("live diagnostics = %+v, want 1 normalized diagnostic", diags)
	}
	live := rep.snapshot()
	if len(live) != 2 || live[0].Type != repository.EventAuditStart || live[1].Type != repository.EventDiagnostic {
		t.Fatalf("live events = %+v, want start + diagnostic before Execute returns", live)
	}

	close(audit.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Audit: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Audit did not return after release")
	}
	if uc.Auditing() {
		t.Fatal("Auditing() = true after Audit returned")
	}
	if audit.observer != nil {
		t.Fatal("diagnostic observer was not cleared after Audit")
	}
	final := rep.snapshot()
	last := final[len(final)-1]
	if last.Type != repository.EventAuditDone || last.Outcome != "ok" {
		t.Fatalf("last event = %+v, want audit.done ok", last)
	}
}

func TestUIConsolePreviewCommandsDeduplicatesAndSkipsManual(t *testing.T) {
	skills := entity.Error("OpenCode", "Skills", "bad frontmatter").WithCode("skills.frontmatter").WithPrimaryAction("envctl run skills")
	shell := entity.Error("Shell", "bashrc", "dead shim").WithCode("shell.bashrc").WithPrimaryAction("envctl run shell")
	manual := entity.Info("OpenCode", "worktree", "prunable").WithCode("worktree.prunable")
	unregistered := entity.Warn("Git", "repo", "drift").WithCode("git.drift").WithPrimaryAction("envctl run git")

	repairs := map[string]func(context.Context) error{
		"skills.frontmatter": func(context.Context) error { return nil },
		"shell.bashrc":       func(context.Context) error { return nil },
	}
	uc, _, _, _ := newConsoleTest(t, []entity.Diagnostic{skills, shell, manual, unregistered}, repairs)
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}

	got := uc.PreviewCommands([]string{"shell.bashrc", "skills.frontmatter", "worktree.prunable", "git.drift", "shell.bashrc"})
	want := []string{"$ envctl run shell", "$ envctl run skills"}
	if len(got) != len(want) {
		t.Fatalf("PreviewCommands = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("PreviewCommands[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestUIConsoleApplyRejectsManualAndUnregisteredCodes(t *testing.T) {
	manual := entity.Info("OpenCode", "worktree", "prunable").WithCode("worktree.prunable")
	unregistered := entity.Warn("Git", "repo", "drift").WithCode("git.drift").WithPrimaryAction("envctl run git")
	called := 0
	uc, _, _, _ := newConsoleTest(t, []entity.Diagnostic{manual, unregistered}, map[string]func(context.Context) error{
		"worktree.prunable": func(context.Context) error { called++; return nil },
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	for _, codes := range [][]string{{"worktree.prunable"}, {"git.drift"}, {"does.not.exist"}, {}} {
		if _, err := uc.Apply(context.Background(), codes, 0); err == nil {
			t.Fatalf("Apply(%v) succeeded, want error", codes)
		}
	}
	if called != 0 {
		t.Fatalf("repair called %d times for rejected apply, want 0", called)
	}
}

func TestUIConsoleApplyCancelledInUndoWindowDoesNotRunRepairs(t *testing.T) {
	code := "skills.frontmatter"
	diag := entity.Error("OpenCode", "Skills", "bad frontmatter").WithCode(code).WithPrimaryAction("envctl run skills")
	called := 0
	uc, _, rep, _ := newConsoleTest(t, []entity.Diagnostic{diag}, map[string]func(context.Context) error{
		code: func(context.Context) error { called++; return nil },
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	events, err := uc.Apply(ctx, []string{code}, 2*time.Second)
	if err == nil {
		t.Fatal("Apply returned nil error, want cancellation")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Apply error = %v, want context.Canceled", err)
	}
	if called != 0 {
		t.Fatalf("repair called %d times despite cancellation, want 0", called)
	}
	if len(events) == 0 || events[len(events)-1].Type != repository.EventOutcome || events[len(events)-1].Outcome != "skipped" {
		t.Fatalf("expected skipped outcome event, got %+v", events)
	}
	if got := rep.snapshot(); len(got) == 0 {
		t.Fatal("reporter received no events")
	}
}

func TestUIConsoleApplyAfterWindowRunsRepairOnceAndEmitsBackup(t *testing.T) {
	code := "shell.bashrc"
	diag := entity.Error("Shell", "bashrc", "dead shim").WithCode(code).WithPrimaryAction("envctl run shell")
	calls := 0
	var fsMgr *filesystem.FileSystemManager
	live := filepath.Join(t.TempDir(), "bashrc")
	if err := os.WriteFile(live, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed live file: %v", err)
	}
	uc, fsMgr, _, _ := newConsoleTest(t, []entity.Diagnostic{diag}, map[string]func(context.Context) error{
		code: func(ctx context.Context) error {
			calls++
			_, err := fsMgr.WriteWithBackup(live, []byte("new"), 0o644)
			return err
		},
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}

	events, err := uc.Apply(context.Background(), []string{code}, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if calls != 1 {
		t.Fatalf("repair calls = %d, want 1", calls)
	}
	var backupEv *repository.ProgressEvent
	changed := false
	for i := range events {
		switch events[i].Type {
		case repository.EventBackup:
			backupEv = &events[i]
		case repository.EventOutcome:
			if events[i].Outcome == "changed" && events[i].Step == code {
				changed = true
			}
		}
	}
	if backupEv == nil || !strings.Contains(backupEv.BackupPath, ".bak.") {
		t.Fatalf("expected EventBackup with .bak. path, got %+v", events)
	}
	if !changed {
		t.Fatalf("expected changed outcome for %s, got %+v", code, events)
	}
	if got, _ := os.ReadFile(live); string(got) != "new" {
		t.Fatalf("live file = %q, want new", got)
	}
	backups := uc.Backups()
	if len(backups) != 1 || backups[0] != backupEv.BackupPath {
		t.Fatalf("Backups() = %v, want [%s]", backups, backupEv.BackupPath)
	}
	if diags := uc.Diagnostics(); len(diags) != 1 || diags[0].Category != entity.DiagOK {
		t.Fatalf("applied diagnostic should resolve to OK, got %+v", diags)
	}
}

func TestUIConsoleUndoCancelsPendingApply(t *testing.T) {
	code := "skills.frontmatter"
	diag := entity.Error("OpenCode", "Skills", "bad frontmatter").WithCode(code).WithPrimaryAction("envctl run skills")
	called := 0
	uc, _, _, _ := newConsoleTest(t, []entity.Diagnostic{diag}, map[string]func(context.Context) error{
		code: func(context.Context) error { called++; return nil },
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	if uc.Undo() {
		t.Fatal("Undo() with nothing pending = true, want false")
	}

	type result struct {
		err error
	}
	done := make(chan result, 1)
	go func() {
		_, err := uc.Apply(context.Background(), []string{code}, 5*time.Second)
		done <- result{err: err}
	}()

	undone := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if uc.Undo() {
			undone = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !undone {
		t.Fatal("Undo() never observed a pending apply")
	}
	select {
	case res := <-done:
		if !errors.Is(res.err, ErrApplyCancelled) {
			t.Fatalf("Apply error = %v, want ErrApplyCancelled", res.err)
		}
	case <-time.After(time.Second):
		t.Fatal("Apply did not return after Undo()")
	}
	if called != 0 {
		t.Fatalf("repair called %d times after undo, want 0", called)
	}
}

func TestUIConsoleRestoreBackupWritesOriginalAndBacksUpCurrent(t *testing.T) {
	uc, _, rep, _ := newConsoleTest(t, nil, nil)
	dir := t.TempDir()
	live := filepath.Join(dir, "config.txt")
	backup := live + ".bak.20270101-143220"
	if err := os.WriteFile(live, []byte("A"), 0o644); err != nil {
		t.Fatalf("seed live: %v", err)
	}
	if err := os.WriteFile(backup, []byte("B"), 0o644); err != nil {
		t.Fatalf("seed backup: %v", err)
	}

	if err := uc.RestoreBackup(context.Background(), backup); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	got, err := os.ReadFile(live)
	if err != nil {
		t.Fatalf("read live: %v", err)
	}
	if string(got) != "B" {
		t.Fatalf("live content = %q, want B", got)
	}
	backups := uc.Backups()
	if len(backups) != 1 {
		t.Fatalf("Backups() after restore = %v, want 1 new backup of current state", backups)
	}
	current, err := os.ReadFile(backups[0])
	if err != nil {
		t.Fatalf("read new backup: %v", err)
	}
	if string(current) != "A" {
		t.Fatalf("new backup content = %q, want A (state before restore)", current)
	}
	foundBackupEvent := false
	for _, ev := range rep.snapshot() {
		if ev.Type == repository.EventBackup && ev.BackupPath == backups[0] {
			foundBackupEvent = true
		}
	}
	if !foundBackupEvent {
		t.Fatalf("restore did not emit EventBackup: %+v", rep.snapshot())
	}

	if err := uc.RestoreBackup(context.Background(), live); err == nil {
		t.Fatal("RestoreBackup accepted a non-backup path")
	}
	if err := uc.RestoreBackup(context.Background(), filepath.Join(dir, "nope.txt.bak.20270101-000000")); err == nil {
		t.Fatal("RestoreBackup accepted a missing backup file")
	}
}

func TestNormalizeDiagnosticExtractsPrimaryActionFromProseHint(t *testing.T) {
	cases := []struct {
		name    string
		cat     entity.DiagnosticStatus
		fixHint string
		want    string
	}{
		{"single-quoted simple command", entity.DiagWarning, "run 'envctl run shell' to apply NODE_PATH", "envctl run shell"},
		{"backtick command", entity.DiagError, "run `envctl run skills` to redeploy", "envctl run skills"},
		{"flag-bearing command stays manual", entity.DiagWarning, "run `envctl run desktop --profile desktop-atual --with-performance`", ""},
		{"second command wins when first has flags", entity.DiagWarning, "run `envctl run desktop --with-rede` or `envctl run shell`", "envctl run shell"},
		{"info never gets primary action", entity.DiagInfo, "run 'envctl run shell'", ""},
		{"prose without envctl", entity.DiagWarning, "fix it manually", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var d entity.Diagnostic
			switch tc.cat {
			case entity.DiagError:
				d = entity.Error("Shell", "bashrc", "details", tc.fixHint)
			case entity.DiagInfo:
				d = entity.Info("Shell", "bashrc", "details", tc.fixHint)
			default:
				d = entity.Warn("Shell", "bashrc", "details", tc.fixHint)
			}
			got := normalizeDiagnostic(d)
			if got.Code == "" {
				t.Fatal("normalizeDiagnostic left Code empty")
			}
			if got.PrimaryAction != tc.want {
				t.Fatalf("PrimaryAction = %q, want %q", got.PrimaryAction, tc.want)
			}
		})
	}
}

func TestUIConsoleAuditNormalizesProseHintAndRunsSubsystemRepair(t *testing.T) {
	diag := entity.Warn("Shell", "bashrc", "shim morto", "run 'envctl run shell' to remove it")
	calls := 0
	uc, _, _, _ := newConsoleTest(t, []entity.Diagnostic{diag}, map[string]func(context.Context) error{
		"envctl run shell": func(context.Context) error { calls++; return nil },
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	diags := uc.Diagnostics()
	if len(diags) != 1 {
		t.Fatalf("Diagnostics() = %+v, want 1", diags)
	}
	if diags[0].Code == "" || diags[0].PrimaryAction != "envctl run shell" {
		t.Fatalf("normalized diagnostic = %+v, want Code and PrimaryAction set", diags[0])
	}
	if got := uc.PreviewCommands([]string{diags[0].Code}); len(got) != 1 || got[0] != "$ envctl run shell" {
		t.Fatalf("PreviewCommands = %v, want [$ envctl run shell]", got)
	}
	events, err := uc.Apply(context.Background(), []string{diags[0].Code}, 0)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if calls != 1 {
		t.Fatalf("repair calls = %d, want 1", calls)
	}
	if len(events) == 0 || events[len(events)-1].Outcome != "changed" {
		t.Fatalf("events = %+v, want changed outcome", events)
	}
}

func TestUIConsoleBackupsAndDiagnosticsReturnCopies(t *testing.T) {
	diag := entity.Warn("Git", "repo", "drift").WithCode("git.drift").WithPrimaryAction("envctl run git")
	uc, _, _, _ := newConsoleTest(t, []entity.Diagnostic{diag}, map[string]func(context.Context) error{
		"git.drift": func(context.Context) error { return nil },
	})
	if _, err := uc.Audit(context.Background()); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	d := uc.Diagnostics()
	if len(d) != 1 {
		t.Fatalf("Diagnostics() len = %d, want 1", len(d))
	}
	d[0].Category = entity.DiagError
	if got := uc.Diagnostics(); got[0].Category != entity.DiagWarning {
		t.Fatalf("Diagnostics() leaked internal slice: %+v", got)
	}
}
