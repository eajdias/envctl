package uiweb

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/eajdias/envctl/internal/domain/entity"
	"github.com/eajdias/envctl/internal/domain/repository"
	"github.com/eajdias/envctl/internal/usecase"
)

const (
	defaultUndoSeconds = 3
	maxUndoSeconds     = 60
	maxRequestBody     = 1 << 20
)

type consoleState struct {
	Diagnostics   []entity.Diagnostic          `json:"diagnostics"`
	Backups       []string                     `json:"backups"`
	Auditing      bool                         `json:"auditing"`
	Platform      string                       `json:"platform,omitempty"`
	Optimizations []usecase.OptimizationOption `json:"optimizations"`
}

func consoleSnapshot(uc *usecase.UIConsoleUseCase) consoleState {
	return consoleState{
		Diagnostics:   uc.Diagnostics(),
		Backups:       uc.Backups(),
		Auditing:      uc.Auditing(),
		Platform:      uc.PlatformLabel(),
		Optimizations: uc.Optimizations(),
	}
}

type codesRequest struct {
	Codes []string `json:"codes"`
}

type previewResponse struct {
	Commands []string `json:"commands"`
}

type applyRequest struct {
	Codes       []string `json:"codes"`
	UndoSeconds *int     `json:"undo_seconds,omitempty"`
}

type applyResponse struct {
	Status      string                     `json:"status"`
	Events      []repository.ProgressEvent `json:"events,omitempty"`
	Backups     []string                   `json:"backups"`
	Diagnostics []entity.Diagnostic        `json:"diagnostics"`
	Error       string                     `json:"error,omitempty"`
}

type restoreRequest struct {
	Path string `json:"path"`
}

// RegisterConsoleHandlers mounts the console API routes on s. Every route is
// wrapped by the security middleware: session cookie required, plus CSRF
// header on POST. None of these handlers write to the system directly; they
// delegate to UIConsoleUseCase (audit read-only, repairs via check-mode).
func RegisterConsoleHandlers(s *Server, uc *usecase.UIConsoleUseCase) {
	s.HandleFunc("GET /api/console", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, consoleSnapshot(uc))
	})

	s.HandleFunc("GET /api/optimizations", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"platform":      uc.PlatformLabel(),
			"optimizations": uc.Optimizations(),
		})
	})

	s.HandleFunc("POST /api/optimizations/run", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if !decodeJSON(w, r, &req, false) {
			return
		}
		if req.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing optimization id"})
			return
		}
		status, err := uc.RunOptimization(r.Context(), req.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        status,
			"optimizations": uc.Optimizations(),
			"platform":      uc.PlatformLabel(),
		})
	})

	s.HandleFunc("POST /api/audit", func(w http.ResponseWriter, r *http.Request) {
		if _, err := uc.Audit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, consoleSnapshot(uc))
	})

	s.HandleFunc("POST /api/preview", func(w http.ResponseWriter, r *http.Request) {
		var req codesRequest
		if !decodeJSON(w, r, &req, true) {
			return
		}
		writeJSON(w, http.StatusOK, previewResponse{Commands: uc.PreviewCommands(req.Codes)})
	})

	s.HandleFunc("POST /api/undo", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"undone": uc.Undo()})
	})

	s.HandleFunc("POST /api/apply", func(w http.ResponseWriter, r *http.Request) {
		var req applyRequest
		if !decodeJSON(w, r, &req, true) {
			return
		}
		undoSeconds := defaultUndoSeconds
		if req.UndoSeconds != nil {
			undoSeconds = *req.UndoSeconds
		}
		if undoSeconds < 0 {
			undoSeconds = 0
		}
		if undoSeconds > maxUndoSeconds {
			undoSeconds = maxUndoSeconds
		}

		events, err := uc.Apply(r.Context(), req.Codes, time.Duration(undoSeconds)*time.Second)
		resp := applyResponse{
			Events:      events,
			Backups:     uc.Backups(),
			Diagnostics: uc.Diagnostics(),
		}
		switch {
		case err == nil:
			resp.Status = "applied"
			writeJSON(w, http.StatusOK, resp)
		case errors.Is(err, usecase.ErrApplyCancelled):
			resp.Status = "undone"
			writeJSON(w, http.StatusOK, resp)
		case r.Context().Err() != nil:
			resp.Status = "undone"
			writeJSON(w, http.StatusOK, resp)
		default:
			resp.Status = "failed"
			resp.Error = err.Error()
			if failedOutcome(events) {
				writeJSON(w, http.StatusInternalServerError, resp)
			} else {
				writeJSON(w, http.StatusBadRequest, resp)
			}
		}
	})

	s.HandleFunc("POST /api/backups/restore", func(w http.ResponseWriter, r *http.Request) {
		var req restoreRequest
		if !decodeJSON(w, r, &req, true) {
			return
		}
		if err := uc.RestoreBackup(r.Context(), req.Path); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, consoleSnapshot(uc))
	})
}

func failedOutcome(events []repository.ProgressEvent) bool {
	for _, ev := range events {
		if ev.Type == repository.EventOutcome && ev.Outcome == "failed" {
			return true
		}
	}
	return false
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) bool {
	body := http.MaxBytesReader(w, r.Body, maxRequestBody)
	defer body.Close()
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return true
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	//nolint:errcheck // headers are already written; an encode failure has no recovery path.
	_ = json.NewEncoder(w).Encode(payload)
}
