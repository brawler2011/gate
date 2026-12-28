package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/requestid"
)

const requestIDKey = "request_id"

func New(w io.Writer, level slog.Leveler) *slog.Logger {
	var opts *slog.HandlerOptions
	if level != nil {
		opts = &slog.HandlerOptions{Level: level}
	}
	return slog.New(&requestIDHandler{next: slog.NewJSONHandler(w, opts)})
}

// ParseLevel parses a slog level name ("debug", "info", "warn", "error").
// An empty string defaults to slog.LevelInfo.
func ParseLevel(s string) (slog.Level, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return slog.LevelInfo, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(s)); err != nil {
		return slog.LevelInfo, fmt.Errorf("unknown log level %q: want debug, info, warn or error", s)
	}
	return level, nil
}

// Component returns the default logger scoped with a "component" attribute.
func Component(name string) *slog.Logger {
	return WithComponent(slog.Default(), name)
}

// WithComponent returns logger scoped with a "component" attribute.
func WithComponent(logger *slog.Logger, name string) *slog.Logger {
	if logger == nil {
		logger = slog.Default()
	}
	return logger.With(slog.String("component", name))
}

// requestIDHandler attaches request_id from ctx to every record that doesn't already carry one.
type requestIDHandler struct {
	next         slog.Handler
	hasRequestID bool
}

func (h *requestIDHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *requestIDHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.hasRequestID {
		if id := requestid.Get(ctx); id != "" && !recordHasRequestID(r) {
			r = r.Clone()
			r.AddAttrs(slog.String(requestIDKey, id))
		}
	}
	if err := h.next.Handle(ctx, r); err != nil {
		return fmt.Errorf("handle log record: %w", err)
	}
	return nil
}

func (h *requestIDHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	has := h.hasRequestID || slices.ContainsFunc(attrs, isRequestID)
	return &requestIDHandler{next: h.next.WithAttrs(attrs), hasRequestID: has}
}

func (h *requestIDHandler) WithGroup(name string) slog.Handler {
	return &requestIDHandler{next: h.next.WithGroup(name), hasRequestID: h.hasRequestID}
}

func recordHasRequestID(r slog.Record) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		if isRequestID(a) {
			found = true
			return false
		}
		return true
	})
	return found
}

// Inline groups (empty key) are flattened into the record, so their attributes count too.
func isRequestID(a slog.Attr) bool {
	if a.Key == requestIDKey {
		return true
	}
	if a.Key != "" || a.Value.Kind() != slog.KindGroup {
		return false
	}
	return slices.ContainsFunc(a.Value.Group(), isRequestID)
}
