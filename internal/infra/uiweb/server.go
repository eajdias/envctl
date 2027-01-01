package uiweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/eajdias/envctl/internal/domain/repository"
)

const (
	historyLimit        = 200
	subscriberBuffer    = 64
	heartbeatInterval   = 15 * time.Second
	readHeaderTimeout   = 5 * time.Second
	shutdownGracePeriod = 2 * time.Second
)

// Server is the local web console: loopback HTTP listener, embedded assets,
// progress event fan-out over SSE, and the Security boundary from Task 02.
type Server struct {
	policy    Policy
	sec       *Security
	ln        net.Listener
	port      int
	assets    fs.FS
	signinURL string
	mux       *http.ServeMux
	httpSrv   *http.Server

	mu      sync.Mutex
	subs    map[int]chan repository.ProgressEvent
	nextSub int
	history []repository.ProgressEvent
	closed  bool
}

// NewServer binds an ephemeral loopback port, creates the security boundary
// and mints the one-time sign-in URL. The caller must Serve or Close it.
func NewServer(p Policy, assets fs.FS) (*Server, error) {
	if assets == nil {
		return nil, errors.New("uiweb: nil assets")
	}
	ln, port, err := ListenLoopback()
	if err != nil {
		return nil, fmt.Errorf("uiweb: listen: %w", err)
	}
	p.Port = port
	sec := NewSecurity(p)
	code, err := sec.NewSigninCode()
	if err != nil {
		//nolint:errcheck // best-effort cleanup on the error path; the signin failure is the error to return.
		_ = ln.Close()
		return nil, fmt.Errorf("uiweb: signin code: %w", err)
	}
	s := &Server{
		policy:    sec.Policy(),
		sec:       sec,
		ln:        ln,
		port:      port,
		assets:    assets,
		signinURL: fmt.Sprintf("http://127.0.0.1:%d/login?code=%s", port, code),
		mux:       http.NewServeMux(),
		subs:      make(map[int]chan repository.ProgressEvent),
	}
	s.registerBaseRoutes()
	s.httpSrv = &http.Server{
		Handler:           s.sec.Middleware(s.mux),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return s, nil
}

// Port returns the ephemeral loopback port in use.
func (s *Server) Port() int { return s.port }

// SigninURL returns the one-time sign-in URL to print/open.
func (s *Server) SigninURL() string { return s.signinURL }

// Close releases the listener. Safe to call after Serve has shut down.
func (s *Server) Close() error { return s.ln.Close() }

// Handler mounts the UI routes behind the security middleware.
func (s *Server) Handler() http.Handler {
	return s.sec.Middleware(s.mux)
}

// HandleFunc registers an additional route on the server mux. Like the base
// routes, it is wrapped by the security middleware (session + CSRF) and must
// be registered before Serve starts.
func (s *Server) HandleFunc(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, h)
}

func (s *Server) registerBaseRoutes() {
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /app.css", s.handleAsset("app.css", "text/css; charset=utf-8"))
	s.mux.HandleFunc("GET /app.js", s.handleAsset("app.js", "text/javascript; charset=utf-8"))
	s.mux.HandleFunc("GET /events", s.handleEvents)
	s.mux.HandleFunc("GET /api/state", s.handleState)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.serveAsset(w, "index.html", "text/html; charset=utf-8")
}

func (s *Server) handleAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.serveAsset(w, name, contentType)
	}
}

func (s *Server) serveAsset(w http.ResponseWriter, name, contentType string) {
	data, err := fs.ReadFile(s.assets, name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		return
	}
}

// Subscribe returns a channel that receives every event published after the
// call. The channel is closed when the server shuts down.
func (s *Server) Subscribe() <-chan repository.ProgressEvent {
	ch, _ := s.subscribe()
	return ch
}

func (s *Server) subscribe() (<-chan repository.ProgressEvent, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		ch := make(chan repository.ProgressEvent)
		close(ch)
		return ch, func() {}
	}
	id := s.nextSub
	s.nextSub++
	ch := make(chan repository.ProgressEvent, subscriberBuffer)
	s.subs[id] = ch
	cancel := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if c, ok := s.subs[id]; ok {
			delete(s.subs, id)
			close(c)
		}
	}
	return ch, cancel
}

// Report implements repository.ProgressReporter by publishing the event.
func (s *Server) Report(ev repository.ProgressEvent) { s.Publish(ev) }

// History returns a snapshot copy of the bounded event history.
func (s *Server) History() []repository.ProgressEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]repository.ProgressEvent(nil), s.history...)
}

// Publish records ev in the bounded history and fans it out to subscribers.
// Slow subscribers drop their oldest buffered event instead of blocking.
func (s *Server) Publish(ev repository.ProgressEvent) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.history = append(s.history, ev)
	if len(s.history) > historyLimit {
		s.history = s.history[len(s.history)-historyLimit:]
	}
	for _, ch := range s.subs {
		select {
		case ch <- ev:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")

	ch, cancel := s.subscribe()
	defer cancel()

	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			payload, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

type stateSnapshot struct {
	Events []repository.ProgressEvent `json:"events"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	events := append([]repository.ProgressEvent(nil), s.history...)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(stateSnapshot{Events: events}); err != nil {
		http.Error(w, "encode error", http.StatusInternalServerError)
	}
}

// Serve runs the HTTP server until ctx is canceled or the listener fails.
// Canceling ctx shuts down gracefully and closes every subscriber channel.
func (s *Server) Serve(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		err := s.httpSrv.Serve(s.ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
		defer cancel()
		//nolint:errcheck // best-effort graceful shutdown; Serve returns nil once the listener is released.
		_ = s.httpSrv.Shutdown(shutdownCtx)
		s.closeSubscribers()
		<-errCh
		return nil
	case err := <-errCh:
		s.closeSubscribers()
		return err
	}
}

func (s *Server) closeSubscribers() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for id, ch := range s.subs {
		delete(s.subs, id)
		close(ch)
	}
}
