package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/store"
)

type Server struct {
	cfg    *config.Config
	store  *store.Store
	wakeCh chan<- struct{}
	mux    *http.ServeMux
}

func New(cfg *config.Config, st *store.Store, wakeCh chan<- struct{}) *Server {
	s := &Server{
		cfg:    cfg,
		store:  st,
		wakeCh: wakeCh,
		mux:    http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /status", s.handleStatus)
	s.mux.HandleFunc("POST /replay", s.handleReplay)
	s.mux.HandleFunc("POST /mirror", s.handleMirroredSubmit)
	s.mux.HandleFunc("POST /mirror/{path...}", s.handleMirroredSubmit)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) checkSecret(r *http.Request) bool {
	secret := s.cfg.MirrorSecret
	if secret == "" {
		return true
	}
	got := r.Header.Get("X-Mirror-Secret")
	if got == "" {
		got = r.Header.Get("X-Gateway-Secret")
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(secret)) == 1
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.Summary(r.Context(), 20)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

// handleMirroredSubmit accepts raw POST requests mirrored by a reverse proxy (e.g. Nginx mirror)
// from xelez/gate (/tester/?page=submit&action=submit) without modifying any legacy PHP code.
func (s *Server) handleMirroredSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.checkSecret(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4<<20) // 4 MiB limit
	if err := r.ParseForm(); err != nil {
		// Also try multipart in case a fork uses multipart/form-data.
		_ = r.ParseMultipartForm(4 << 20)
	}

	// Only mirror actual solution submissions (action=submit in query or form).
	action := r.URL.Query().Get("action")
	if action == "" {
		action = r.FormValue("action")
	}
	if action != "submit" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	problemID := strings.TrimSpace(r.FormValue("problem_id"))
	// xelez/gate's WT_draw_compiler_selector uses "_compiler"; also accept common fork names.
	compilerID := firstNonEmpty(
		strings.TrimSpace(r.FormValue("_compiler")),
		strings.TrimSpace(r.FormValue("compiler_id")),
		strings.TrimSpace(r.FormValue("compiler")),
	)
	src := r.FormValue("src")
	if problemID == "" || compilerID == "" || strings.TrimSpace(src) == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	cookieHeader := r.Header.Get("Cookie")
	if cookieHeader == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	now := time.Now().UTC()
	reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	if reqID == "" {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d|%s", cookieHeader, problemID, compilerID, now.Unix(), src)))
		reqID = "req_" + hex.EncodeToString(sum[:12])
	}

	ev := store.SubmissionEvent{
		OldSubmissionID: reqID,
		OldContestID:    strings.TrimSpace(r.URL.Query().Get("contest_id")),
		OldProblemID:    problemID,
		OldCompilerID:   compilerID,
		Source:          src,
		CookieHeader:    cookieHeader,
		SubmittedAt:     now,
	}

	id, created, err := s.store.Enqueue(r.Context(), ev)
	if err != nil {
		slog.ErrorContext(r.Context(), "enqueue_mirror_failed", "request_id", reqID, "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	slog.InfoContext(r.Context(), "mirrored_submission_enqueued",
		"event_id", id,
		"request_id", reqID,
		"old_problem_id", problemID,
		"compiler", compilerID,
		"duplicate", !created,
	)

	if created && s.wakeCh != nil {
		select {
		case s.wakeCh <- struct{}{}:
		default:
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	if !s.checkSecret(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid mirror secret"})
		return
	}
	var statuses []store.Status
	if q := r.URL.Query().Get("status"); q != "" {
		for _, part := range strings.Split(q, ",") {
			statuses = append(statuses, store.Status(strings.TrimSpace(part)))
		}
	}
	replayed, err := s.store.Replay(r.Context(), statuses)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	if replayed > 0 && s.wakeCh != nil {
		select {
		case s.wakeCh <- struct{}{}:
		default:
		}
	}
	slog.InfoContext(r.Context(), "events_replayed", "count", replayed)
	writeJSON(w, http.StatusOK, map[string]any{"replayed": replayed})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}
