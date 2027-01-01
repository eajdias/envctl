package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/eajdias/envctl/internal/domain/repository"
)

// OptimizationOption describes a debloat/optimization action surfaced by the
// web console. The catalog is built server-side from the detected OS so the
// browser never hardcodes platform capabilities.
type OptimizationOption struct {
	ID                string `json:"id"`
	Group             string `json:"group"` // debloat | optimization | cleanup
	Title             string `json:"title"`
	Description       string `json:"description"`
	Command           string `json:"command"`
	SourceCommand     string `json:"source_command,omitempty"`
	Risk              string `json:"risk"` // low | medium | high
	RequiresAdmin     bool   `json:"requires_admin"`
	Undoable          bool   `json:"undoable"`
	External          bool   `json:"external"`
	Credit            string `json:"credit,omitempty"`
	CreditURL         string `json:"credit_url,omitempty"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// OptimizationExecutor runs one optimization action. Errors are surfaced as a
// failed run.outcome event by RunOptimization.
type OptimizationExecutor func(ctx context.Context) error

// SetOptimizations installs the OS-detected optimization catalog and its
// executors. An option marked available without an executor is downgraded to
// unavailable so the UI never offers an action that cannot run.
func (uc *UIConsoleUseCase) SetOptimizations(options []OptimizationOption, runners map[string]OptimizationExecutor, platformLabel string) {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	uc.optimizations = append([]OptimizationOption(nil), options...)
	uc.optimizationRunners = make(map[string]OptimizationExecutor, len(runners))
	for id, fn := range runners {
		if fn != nil {
			uc.optimizationRunners[id] = fn
		}
	}
	for i := range uc.optimizations {
		if !uc.optimizations[i].Available {
			continue
		}
		if _, ok := uc.optimizationRunners[uc.optimizations[i].ID]; !ok {
			uc.optimizations[i].Available = false
			uc.optimizations[i].UnavailableReason = "executor unavailable"
		}
	}
	uc.platformLabel = platformLabel
}

// Optimizations returns a copy of the OS-detected optimization catalog.
func (uc *UIConsoleUseCase) Optimizations() []OptimizationOption {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return append([]OptimizationOption(nil), uc.optimizations...)
}

// PlatformLabel returns the human-readable OS/platform label for the catalog.
func (uc *UIConsoleUseCase) PlatformLabel() string {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return uc.platformLabel
}

// RunOptimization executes one catalog option by id, publishing run.step,
// run.outcome and session.done events. Unknown, unavailable or busy options
// are rejected before any executor runs.
func (uc *UIConsoleUseCase) RunOptimization(ctx context.Context, id string) (string, error) {
	uc.mu.Lock()
	var opt OptimizationOption
	found := false
	for _, o := range uc.optimizations {
		if o.ID == id {
			opt = o
			found = true
			break
		}
	}
	if !found {
		uc.mu.Unlock()
		return "", fmt.Errorf("optimization %q is not available on this system", id)
	}
	if !opt.Available {
		uc.mu.Unlock()
		reason := opt.UnavailableReason
		if reason == "" {
			reason = "unavailable on this system"
		}
		return "", fmt.Errorf("optimization %q: %s", id, reason)
	}
	runner := uc.optimizationRunners[id]
	if runner == nil {
		uc.mu.Unlock()
		return "", fmt.Errorf("optimization %q has no executor", id)
	}
	if uc.optimizationRunning {
		uc.mu.Unlock()
		return "", errors.New("another optimization is already running")
	}
	uc.optimizationRunning = true
	uc.mu.Unlock()
	defer func() {
		uc.mu.Lock()
		uc.optimizationRunning = false
		uc.mu.Unlock()
	}()

	uc.emit(repository.ProgressEvent{Type: repository.EventStep, Command: opt.Command, Step: id, Current: 0, Total: 1})
	runErr := runner(ctx)
	if runErr != nil {
		uc.emit(repository.ProgressEvent{Type: repository.EventOutcome, Command: opt.Command, Step: id, Outcome: "failed", Message: runErr.Error()})
		uc.emit(repository.ProgressEvent{Type: repository.EventDone, Command: opt.Command, Message: "failed"})
		return "failed", runErr
	}
	uc.emit(repository.ProgressEvent{Type: repository.EventOutcome, Command: opt.Command, Step: id, Outcome: "changed"})
	uc.emit(repository.ProgressEvent{Type: repository.EventDone, Command: opt.Command, Message: "applied"})
	return "applied", nil
}
