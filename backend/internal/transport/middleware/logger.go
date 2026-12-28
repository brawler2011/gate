package middleware

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg/requestid"
	ogenmiddleware "github.com/ogen-go/ogen/middleware"
)

// nginx's code for a client that closed the connection before the response.
const statusClientClosedRequest = 499

// RouteSPA is the synthetic route label used for static frontend assets and SPA fallback responses.
const RouteSPA = "spa"

// requestLog lets the error handler and auth middleware attach metadata to the request's single log line.
type requestLog struct {
	route       string
	userID      uuid.UUID
	authKind    string
	errorCode   string
	err         error
	written     bool
	writeFailed bool
}

type requestLogKey struct{}

// SetRoute records the matched route template on the active request log.
func SetRoute(ctx context.Context, route string) {
	if route == "" {
		return
	}
	if state, ok := ctx.Value(requestLogKey{}).(*requestLog); ok {
		state.route = route
	}
}

// SetActor records the authenticated user and auth mechanism on the active request log.
func SetActor(ctx context.Context, userID uuid.UUID, authKind string) {
	if state, ok := ctx.Value(requestLogKey{}).(*requestLog); ok {
		state.userID = userID
		state.authKind = authKind
	}
}

// RecordRoute is an ogen middleware that records the matched OpenAPI route template even on public endpoints.
func RecordRoute(req ogenmiddleware.Request, next ogenmiddleware.Next) (ogenmiddleware.Response, error) {
	if req.Raw != nil {
		SetRoute(req.Context, req.Raw.Pattern)
	}
	return next(req)
}

// Only the first failure is kept: once the client is gone every later write fails the same way.
func (s *requestLog) recordWriteError(err error) {
	if err != nil && !s.writeFailed {
		s.writeFailed = true
		s.err = errors.Join(s.err, fmt.Errorf("write response: %w", err))
	}
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	state  *requestLog
}

func (w *responseRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseRecorder) WriteHeader(code int) {
	if !w.state.written && (code == http.StatusSwitchingProtocols || code >= http.StatusOK) {
		w.status = code
		w.state.written = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseRecorder) Write(p []byte) (int, error) {
	w.state.written = true
	n, err := w.ResponseWriter.Write(p)
	w.state.recordWriteError(err)
	return n, err //nolint:wrapcheck // The writer's own error is the contract of http.ResponseWriter.
}

func (w *responseRecorder) ReadFrom(r io.Reader) (int64, error) {
	w.state.written = true
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(r)
		w.state.recordWriteError(err)
		return n, err //nolint:wrapcheck // Preserve underlying writer error contract.
	}
	n, err := io.Copy(struct{ io.Writer }{w}, r)
	w.state.recordWriteError(err)
	return n, err //nolint:wrapcheck // Preserve underlying writer error contract.
}

func (w *responseRecorder) Flush() {
	w.state.written = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.status = http.StatusSwitchingProtocols
		w.state.written = true
	}
	return conn, rw, err //nolint:wrapcheck // Preserve underlying hijacker error contract.
}

// RequestLoggerMiddleware preserves the writer's optional interfaces for streaming and upgrades.
func RequestLoggerMiddleware(logger *slog.Logger, fallbackRoute func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			id := r.Header.Get(requestid.Header)
			if !requestid.Valid(id) {
				id = uuid.New().String()
			}
			w.Header().Set(requestid.Header, id)
			state := &requestLog{}
			ctx := context.WithValue(requestid.With(r.Context(), id), requestLogKey{}, state)
			r = r.WithContext(ctx)
			sw := &responseRecorder{ResponseWriter: w, status: http.StatusOK, state: state}
			defer func() {
				if state.route == "" {
					state.route = fallbackRoute(r)
				}
				attrs := []slog.Attr{
					slog.String("method", r.Method),
					slog.String("route", state.route),
				}
				if state.userID != uuid.Nil() {
					attrs = append(attrs, slog.String("user_id", state.userID.String()))
					if state.authKind != "" {
						attrs = append(attrs, slog.String("actor_type", state.authKind))
					}
				}
				recovered := recover()
				recoveredErr, _ := recovered.(error)
				abort := errors.Is(recoveredErr, http.ErrAbortHandler)
				committed := state.written
				if recovered != nil {
					attrs = append(attrs, slog.String("panic", fmt.Sprint(recovered)), slog.String("stack", string(debug.Stack())))
					if !committed && !abort {
						_ = writeProblem(sw, newProblem(ctx, errors.New("panic")))
					}
				}
				if state.errorCode != "" {
					attrs = append(attrs, slog.String("error_code", state.errorCode))
				}
				if state.err != nil {
					attrs = append(attrs, slog.String("error", state.err.Error()))
				}
				attrs = append(attrs, slog.Int("status", sw.status), slog.Int64("duration_ms", time.Since(start).Milliseconds()))
				level := requestLevel(state.route, sw.status)
				if recovered != nil && !abort {
					level = slog.LevelError
				}
				logger.LogAttrs(ctx, level, "http_request_completed", attrs...)
				switch {
				case abort:
					panic(recovered)
				case recovered != nil && committed:
					// Without an abort the server would end a truncated response as if it were complete.
					panic(http.ErrAbortHandler)
				}
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

func requestLevel(route string, status int) slog.Level {
	if status < 400 && isQuietRoute(route) {
		return slog.LevelDebug
	}
	return statusLevel(status)
}

func isQuietRoute(route string) bool {
	return route == "/health" || route == "/ready" || route == RouteSPA
}

func statusLevel(status int) slog.Level {
	switch {
	case status == statusClientClosedRequest:
		return slog.LevelInfo
	case status >= 500:
		return slog.LevelError
	case status == http.StatusTooManyRequests:
		return slog.LevelWarn
	}
	return slog.LevelInfo
}
