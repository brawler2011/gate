package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"log/slog"
	"testing"
)

func TestSanitization_RedactSensitiveSlogAttrs(t *testing.T) {
	attrPass := slog.String("password", "plain_password")
	redactedPass := logging.RedactSensitiveSlogAttrs(nil, attrPass)
	assert.Equal(t, logging.RedactedValue, redactedPass.Value.String())

	attrSession := slog.String("session_id", "sess-12345")
	redactedSession := logging.RedactSensitiveSlogAttrs(nil, attrSession)
	assert.Equal(t, logging.RedactedValue, redactedSession.Value.String())

	attrUser := slog.String("user_id", "usr-999")
	keptUser := logging.RedactSensitiveSlogAttrs(nil, attrUser)
	assert.Equal(t, "usr-999", keptUser.Value.String())

	attrBearer := slog.String("custom_header", "Bearer secret-payload")
	redactedBearer := logging.RedactSensitiveSlogAttrs(nil, attrBearer)
	assert.Equal(t, "Bearer "+logging.RedactedValue, redactedBearer.Value.String())

	attrAuthHeader := slog.String("auth_header", "some-auth-value")
	redactedAuthHeader := logging.RedactSensitiveSlogAttrs(nil, attrAuthHeader)
	assert.Equal(t, logging.RedactedValue, redactedAuthHeader.Value.String())

	emptyAttr := slog.Attr{}
	assert.Equal(t, emptyAttr, logging.RedactSensitiveSlogAttrs(nil, emptyAttr))

	groupAttr := slog.Group("details",
		slog.String("email", "user@example.com"),
		slog.String("token", "secret_token_val"),
	)
	redactedGroup := logging.RedactSensitiveSlogAttrs(nil, groupAttr)
	groupVal := redactedGroup.Value.Group()
	require.Len(t, groupVal, 2)
	assert.Equal(t, "user@example.com", groupVal[0].Value.String())
	assert.Equal(t, logging.RedactedValue, groupVal[1].Value.String())
}

func TestSanitization_SanitizingHandler(t *testing.T) {
	var buf bytes.Buffer
	baseHandler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})
	sanitizingHandler := logging.NewSanitizingHandler(baseHandler)
	assert.True(t, sanitizingHandler.Enabled(context.Background(), slog.LevelInfo))

	logger := slog.New(sanitizingHandler)

	logger.With("token", "ctx-token-123").
		WithGroup("meta").
		Info("user action",
			"user_id", "u-1",
			"password", "secret-password",
			"session_id", "sess-abc",
			"tests_passed", 15,
		)

	output := buf.String()
	assert.NotContains(t, output, "secret-password")
	assert.NotContains(t, output, "sess-abc")
	assert.NotContains(t, output, "ctx-token-123")
	assert.Contains(t, output, logging.RedactedValue)
	assert.Contains(t, output, "u-1")
	assert.Contains(t, output, `"tests_passed":15`)

	var parsed map[string]any
	err := json.Unmarshal(buf.Bytes(), &parsed)
	require.NoError(t, err)
	assert.Equal(t, logging.RedactedValue, parsed["token"])

	metaMap, ok := parsed["meta"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, logging.RedactedValue, metaMap["password"])
	assert.Equal(t, logging.RedactedValue, metaMap["session_id"])
	assert.Equal(t, "u-1", metaMap["user_id"])
}
