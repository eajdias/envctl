package usecase

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func TestSaveAuditSnapshotWritesTimestampedAndLatest(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 1, 12, 30, 45, 0, time.UTC)
	report := &AuditReport{
		Diagnostics: []entity.Diagnostic{
			entity.Warn("Shell", "bashrc", "dead shim", "run 'envctl run shell'").WithCode("shell.bashrc").WithPrimaryAction("envctl run shell"),
			entity.OK("System", "PATH", "ok").WithCode("system.path"),
		},
		TotalChecks: 2,
		Passed:      1,
		Warnings:    1,
		Diffs: []FileDiff{
			{Target: "~/.bashrc", Unified: "--- provisioned\n+++ on disk\n-old\n+new\n"},
		},
	}

	path, err := SaveAuditSnapshot(dir, report, "v2.4.0", now)
	if err != nil {
		t.Fatalf("SaveAuditSnapshot: %v", err)
	}
	if !strings.HasSuffix(path, "audit-20270101-123045.json") {
		t.Fatalf("path = %q, want timestamped audit-20270101-123045.json", path)
	}
	if filepath.Dir(path) != filepath.Join(dir, "audits") {
		t.Fatalf("path dir = %q, want <state>/audits", filepath.Dir(path))
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var decoded AuditSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode snapshot JSON: %v", err)
	}
	if decoded.Schema != AuditSnapshotSchema {
		t.Fatalf("schema = %d, want %d", decoded.Schema, AuditSnapshotSchema)
	}
	if decoded.EnvctlVersion != "v2.4.0" || !decoded.GeneratedAt.Equal(now) {
		t.Fatalf("metadata = version %q at %s, want v2.4.0 at %s", decoded.EnvctlVersion, decoded.GeneratedAt, now)
	}
	if decoded.Report == nil || decoded.Report.TotalChecks != 2 || decoded.Report.Warnings != 1 || decoded.Report.Errors != 0 {
		t.Fatalf("report = %+v, want totals preserved", decoded.Report)
	}
	if len(decoded.Report.Diagnostics) != 2 || decoded.Report.Diagnostics[0].Code != "shell.bashrc" || decoded.Report.Diagnostics[0].PrimaryAction != "envctl run shell" {
		t.Fatalf("diagnostics not preserved: %+v", decoded.Report.Diagnostics)
	}
	if len(decoded.Report.Diffs) != 1 || decoded.Report.Diffs[0].Target != "~/.bashrc" {
		t.Fatalf("diffs not preserved: %+v", decoded.Report.Diffs)
	}

	latestPath := filepath.Join(dir, "audits", "latest.json")
	latestRaw, err := os.ReadFile(latestPath)
	if err != nil {
		t.Fatalf("read latest.json: %v", err)
	}
	if string(latestRaw) != string(raw) {
		t.Fatal("latest.json differs from the timestamped snapshot")
	}

	loaded, err := LoadLatestAuditSnapshot(dir)
	if err != nil {
		t.Fatalf("LoadLatestAuditSnapshot: %v", err)
	}
	if loaded.Report.TotalChecks != 2 || loaded.Report.Diagnostics[0].Target != "bashrc" || len(loaded.Report.Diffs) != 1 {
		t.Fatalf("loaded snapshot mismatch: %+v", loaded)
	}
}

func TestSaveAuditSnapshotKeepsHistoryAndHandlesSameSecondCollision(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	r1 := &AuditReport{TotalChecks: 1, Warnings: 1}
	r2 := &AuditReport{TotalChecks: 2, Errors: 1}

	p1, err := SaveAuditSnapshot(dir, r1, "v2.4.0", now)
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	p2, err := SaveAuditSnapshot(dir, r2, "v2.4.0", now)
	if err != nil {
		t.Fatalf("second save: %v", err)
	}
	if p1 == p2 {
		t.Fatalf("same-second saves collided on %q", p1)
	}
	for _, p := range []string{p1, p2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("history file %s missing: %v", p, err)
		}
	}

	later := now.Add(5 * time.Minute)
	r3 := &AuditReport{TotalChecks: 3}
	p3, err := SaveAuditSnapshot(dir, r3, "v2.4.0", later)
	if err != nil {
		t.Fatalf("third save: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "audits"))
	if err != nil {
		t.Fatalf("read audits dir: %v", err)
	}
	// 3 timestamped snapshots + latest.json
	if len(entries) != 4 {
		t.Fatalf("audits dir has %d entries, want 4 (3 snapshots + latest.json)", len(entries))
	}
	if _, err := os.Stat(p3); err != nil {
		t.Fatalf("newest snapshot missing: %v", err)
	}
	loaded, err := LoadLatestAuditSnapshot(dir)
	if err != nil {
		t.Fatalf("LoadLatestAuditSnapshot: %v", err)
	}
	if loaded.Report.TotalChecks != 3 {
		t.Fatalf("latest report = %+v, want the newest save (3 checks)", loaded.Report)
	}
}

func TestLoadLatestAuditSnapshotErrorsWhenMissing(t *testing.T) {
	if _, err := LoadLatestAuditSnapshot(t.TempDir()); err == nil {
		t.Fatal("LoadLatestAuditSnapshot on empty dir succeeded, want error")
	}
	if _, err := LoadLatestAuditSnapshot(""); err == nil {
		t.Fatal("LoadLatestAuditSnapshot with empty dir succeeded, want error")
	}
	if _, err := SaveAuditSnapshot("", &AuditReport{}, "dev", time.Now()); err == nil {
		t.Fatal("SaveAuditSnapshot with empty dir succeeded, want error")
	}
	if _, err := SaveAuditSnapshot(t.TempDir(), nil, "dev", time.Now()); err == nil {
		t.Fatal("SaveAuditSnapshot with nil report succeeded, want error")
	}
}

func TestDoctorAuditUseCaseHistoryDirSetter(t *testing.T) {
	uc := &DoctorAuditUseCase{}
	if got := uc.LastSnapshotPath(); got != "" {
		t.Fatalf("LastSnapshotPath() = %q, want empty before any audit", got)
	}
	uc.SetHistoryDir(t.TempDir())
	if uc.historyDir == "" {
		t.Fatal("SetHistoryDir did not store the dir")
	}
}
