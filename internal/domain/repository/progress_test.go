package repository

import (
	"testing"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
)

func TestEventTypeWireNamesAreStable(t *testing.T) {
	want := map[EventType]string{
		EventAuditStart: "audit.start",
		EventDiagnostic: "audit.diagnostic",
		EventAuditDone:  "audit.done",
		EventStep:       "run.step",
		EventOutcome:    "run.outcome",
		EventBackup:     "run.backup",
		EventDone:       "session.done",
	}
	for ev, name := range want {
		if string(ev) != name {
			t.Errorf("wire name = %q, want %q", string(ev), name)
		}
	}
}

func TestNoopReporterAcceptsAllEventTypes(t *testing.T) {
	var r ProgressReporter = NoopReporter{}
	events := []ProgressEvent{
		{Type: EventAuditStart, Command: "doctor"},
		{Type: EventDiagnostic, Diagnostic: &entity.Diagnostic{Category: entity.DiagWarning}},
		{Type: EventStep, Step: "winget", Current: 1, Total: 3},
		{Type: EventOutcome, Outcome: "changed"},
		{Type: EventBackup, BackupPath: "~/.bashrc.bak.20270101-143220"},
		{Type: EventDone, Message: "done", At: time.Now()},
	}
	for _, ev := range events {
		r.Report(ev)
	}
}
