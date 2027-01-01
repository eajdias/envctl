package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eajdias/envctl/internal/domain/repository"
)

func TestUIConsoleRunOptimizationSuccessEmitsEvents(t *testing.T) {
	rep := &recordingReporter{}
	uc := NewUIConsoleUseCase(nil, nil, rep, nil)
	calls := 0
	opts := []OptimizationOption{{
		ID: "cleanup", Group: "cleanup", Title: "Limpeza", Description: "d", Command: "envctl run cleanup", Risk: "low", Available: true,
	}}
	uc.SetOptimizations(opts, map[string]OptimizationExecutor{
		"cleanup": func(ctx context.Context) error {
			calls++
			return nil
		},
	}, "windows · amd64")

	if got := uc.PlatformLabel(); got != "windows · amd64" {
		t.Fatalf("PlatformLabel() = %q, want windows · amd64", got)
	}
	status, err := uc.RunOptimization(context.Background(), "cleanup")
	if err != nil {
		t.Fatalf("RunOptimization: %v", err)
	}
	if status != "applied" {
		t.Fatalf("status = %q, want applied", status)
	}
	if calls != 1 {
		t.Fatalf("runner calls = %d, want 1", calls)
	}
	events := rep.snapshot()
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3 (step, outcome, done): %+v", len(events), events)
	}
	if events[0].Type != repository.EventStep || events[0].Step != "cleanup" || events[0].Command != "envctl run cleanup" {
		t.Fatalf("first event = %+v, want run.step", events[0])
	}
	if events[1].Type != repository.EventOutcome || events[1].Outcome != "changed" {
		t.Fatalf("second event = %+v, want run.outcome changed", events[1])
	}
	if events[2].Type != repository.EventDone {
		t.Fatalf("third event = %+v, want session.done", events[2])
	}
}

func TestUIConsoleRunOptimizationFailureReportsOutcome(t *testing.T) {
	rep := &recordingReporter{}
	uc := NewUIConsoleUseCase(nil, nil, rep, nil)
	boom := errors.New("boom")
	uc.SetOptimizations([]OptimizationOption{{
		ID: "windows.debloat", Group: "debloat", Title: "Debloat", Command: "envctl run debloat", Risk: "medium", Available: true,
	}}, map[string]OptimizationExecutor{
		"windows.debloat": func(context.Context) error { return boom },
	}, "windows · amd64")

	status, err := uc.RunOptimization(context.Background(), "windows.debloat")
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want boom", err)
	}
	if status != "failed" {
		t.Fatalf("status = %q, want failed", status)
	}
	events := rep.snapshot()
	if len(events) != 3 || events[1].Outcome != "failed" || events[1].Message != "boom" {
		t.Fatalf("events = %+v, want failed outcome with message", events)
	}
}

func TestUIConsoleRunOptimizationRejectsInvalidTargets(t *testing.T) {
	uc := NewUIConsoleUseCase(nil, nil, nil, nil)
	called := 0
	uc.SetOptimizations([]OptimizationOption{
		{ID: "available-no-runner", Available: true, Command: "x"},
		{ID: "unavailable", Available: false, UnavailableReason: "needs Ubuntu 24.04", Command: "y"},
		{ID: "fail-first", Available: true, Command: "z"},
	}, map[string]OptimizationExecutor{
		"unavailable": func(context.Context) error { called++; return nil },
		"fail-first":  func(context.Context) error { called++; return nil },
	}, "linux · ubuntu 24.04")

	for _, id := range []string{"missing", "unavailable", "available-no-runner"} {
		if _, err := uc.RunOptimization(context.Background(), id); err == nil {
			t.Fatalf("RunOptimization(%q) succeeded, want error", id)
		}
	}
	if called != 0 {
		t.Fatalf("executor called %d times for rejected options, want 0", called)
	}

	// SetOptimizations downgrades an available option without an executor.
	opts := uc.Optimizations()
	for _, o := range opts {
		if o.ID == "available-no-runner" && (o.Available || o.UnavailableReason == "") {
			t.Fatalf("orphan available option = %+v, want unavailable with reason", o)
		}
	}

	// Concurrent execution while one option is running is rejected.
	release := make(chan struct{})
	started := make(chan struct{})
	uc.SetOptimizations([]OptimizationOption{
		{ID: "slow", Available: true, Command: "slow"},
	}, map[string]OptimizationExecutor{
		"slow": func(context.Context) error {
			close(started)
			<-release
			return nil
		},
	}, "linux · ubuntu 24.04")
	done := make(chan error, 1)
	go func() {
		_, err := uc.RunOptimization(context.Background(), "slow")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("slow optimization did not start")
	}
	if _, err := uc.RunOptimization(context.Background(), "slow"); err == nil {
		t.Fatal("concurrent RunOptimization succeeded, want busy error")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("slow RunOptimization returned %v", err)
	}
}
