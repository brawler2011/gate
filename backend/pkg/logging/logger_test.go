package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/brawler2011/gate/backend/pkg/requestid"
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

func TestRequestIDInjection(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, nil)
	ctx := requestid.With(context.Background(), "req-123")

	logger.InfoContext(ctx, "hello")
	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	require.Equal(t, "req-123", entry["request_id"])

	// Explicit request_id is preserved without duplication.
	buf.Reset()
	logger.InfoContext(ctx, "explicit", "request_id", "req-custom")
	require.Equal(t, 1, bytes.Count(buf.Bytes(), []byte(`"request_id"`)))
	require.Contains(t, buf.String(), `"request_id":"req-custom"`)
}
