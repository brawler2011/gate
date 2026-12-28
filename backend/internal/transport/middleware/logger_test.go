package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/stretchr/testify/require"
)

func TestRequestLoggerQuietRoutesAndActor(t *testing.T) {
	t.Run("quiet routes drop to debug on 2xx and log info on 4xx", func(t *testing.T) {
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
		h := RequestLoggerMiddleware(logger, func(r *http.Request) string {
			if r.URL.Path == "/health" {
				return "/health"
			}
			return "unmatched"
		})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health":
				w.WriteHeader(http.StatusOK)
			case "/assets/app.js":
				SetRoute(r.Context(), RouteSPA)
				w.WriteHeader(http.StatusOK)
			case "/assets/missing.js":
				SetRoute(r.Context(), RouteSPA)
				w.WriteHeader(http.StatusNotFound)
			}
		}))

		for _, path := range []string{"/health", "/assets/app.js"} {
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusOK, rr.Code)
		}
		require.Empty(t, buf.String(), "200 health/spa requests should not log at INFO")

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
		require.Equal(t, http.StatusNotFound, rr.Code)

		var entry map[string]any
		require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
		require.Equal(t, "INFO", entry["level"])
		require.Equal(t, RouteSPA, entry["route"])
		require.Nil(t, entry["event"])
	})

	t.Run("business error logs error_code at INFO and 429 at WARN", func(t *testing.T) {
		var buf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
		h := RequestLoggerMiddleware(logger, func(r *http.Request) string { return r.URL.Path })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/submissions":
				_ = writeProblem(w, NewProblem(r.Context(), pkg.ErrDuplicateSubmission))
			case "/limited":
				_ = writeProblem(w, NewProblem(r.Context(), &pkg.RateLimitError{}))
			}
		}))

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/submissions", nil))
		require.Equal(t, http.StatusConflict, rr.Code)

		var entry map[string]any
		require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
		require.Equal(t, "INFO", entry["level"])
		require.Equal(t, string(pkg.ErrDuplicateSubmission.Code), entry["error_code"])

		buf.Reset()
		rr = httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/limited", nil))
		require.Equal(t, http.StatusTooManyRequests, rr.Code)

		entry = nil
		require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
		require.Equal(t, "WARN", entry["level"])
		require.Equal(t, string(pkg.CodeRateLimited), entry["error_code"])
	})

	t.Run("authenticated request logs user_id and actor_type without redaction", func(t *testing.T) {
		var buf bytes.Buffer
		var level slog.LevelVar
		logger := logging.New(&buf, &level)
		uid := uuid.New()
		h := RequestLoggerMiddleware(logger, func(*http.Request) string { return "/users/me" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			SetActor(r.Context(), uid, "session")
			w.WriteHeader(http.StatusOK)
		}))

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/users/me", nil))
		require.Equal(t, http.StatusOK, rr.Code)

		var entry map[string]any
		require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
		require.Equal(t, uid.String(), entry["user_id"])
		require.Equal(t, "session", entry["actor_type"])
		require.Nil(t, entry["event"])
	})
}
