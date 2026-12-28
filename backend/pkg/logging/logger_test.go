package logging

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseLevel(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want slog.Level
	}{
		{"", slog.LevelInfo},
		{"debug", slog.LevelDebug},
		{"INFO", slog.LevelInfo},
		{" warn ", slog.LevelWarn},
		{"error", slog.LevelError},
	} {
		got, err := ParseLevel(tc.in)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}

	_, err := ParseLevel("verbose")
	require.Error(t, err)
}

func TestNewWithLevelVarAndComponent(t *testing.T) {
	var buf bytes.Buffer
	var level slog.LevelVar
	logger := WithComponent(New(&buf, &level), "http")

	logger.Debug("hidden")
	require.Empty(t, buf.String())

	level.Set(slog.LevelDebug)
	logger.Debug("visible")
	require.Contains(t, buf.String(), `"component":"http"`)
	require.Contains(t, buf.String(), `"msg":"visible"`)
}
