package logging

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

func New(w io.Writer, level slog.Leveler) *slog.Logger {
	var opts *slog.HandlerOptions
	if level != nil {
		opts = &slog.HandlerOptions{Level: level}
	}
	return slog.New(NewSanitizingHandler(slog.NewJSONHandler(w, opts)))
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
