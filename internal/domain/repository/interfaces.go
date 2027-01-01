package repository

import (
	"context"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
)

// PackageManager defines operations for installing and checking software packages.
type PackageManager interface {
	Type() entity.PackageType
	IsAvailable(ctx context.Context) bool
	IsInstalled(ctx context.Context, pkg entity.Package) (bool, string, error)
	Install(ctx context.Context, pkg entity.Package) error
	ListInstalled(ctx context.Context) ([]entity.Package, error)
}

// Logger provides structured and persistent execution logging to disk.
type Logger interface {
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
	Debug(format string, args ...any)
	LogCommand(cmd string, args []string, exitCode int, output string, err error)
	LogIdempotency(system, target string, skipped bool, reason string)
	GetLogFilePath() string
	Close() error
}

// EventType identifies a progress event emitted by usecases for live UIs.
// The string values are the wire contract for SSE JSON payloads.
type EventType string

const (
	EventAuditStart EventType = "audit.start"
	EventDiagnostic EventType = "audit.diagnostic"
	EventAuditDone  EventType = "audit.done"
	EventStep       EventType = "run.step"
	EventOutcome    EventType = "run.outcome" // ok | changed | skipped | failed
	EventBackup     EventType = "run.backup"
	EventDone       EventType = "session.done"
)

// ProgressEvent is a UI-agnostic progress signal emitted while a usecase runs.
type ProgressEvent struct {
	Type       EventType          `json:"type"`
	Command    string             `json:"command,omitempty"`
	Step       string             `json:"step,omitempty"`
	Current    int                `json:"current,omitempty"`
	Total      int                `json:"total,omitempty"`
	Outcome    string             `json:"outcome,omitempty"` // ok | changed | skipped | failed (EventOutcome)
	Diagnostic *entity.Diagnostic `json:"diagnostic,omitempty"`
	BackupPath string             `json:"backup_path,omitempty"`
	Message    string             `json:"message,omitempty"`
	At         time.Time          `json:"at"`
}

// ProgressReporter receives progress events; UIs implement it as a sink.
type ProgressReporter interface {
	Report(ProgressEvent)
}

// NoopReporter discards every event, preserving CLI-only behavior.
type NoopReporter struct{}

// Report implements ProgressReporter.
func (NoopReporter) Report(ProgressEvent) {}
