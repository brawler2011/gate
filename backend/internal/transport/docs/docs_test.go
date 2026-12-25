package docs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublicOpenAPIJSONFiltersCookieOnlyEndpoints(t *testing.T) {
	raw, err := PublicOpenAPIJSON()
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))

	components, ok := doc["components"].(map[string]any)
	require.True(t, ok)
	schemes, ok := components["securitySchemes"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, schemes, "bearerAuth")
	assert.NotContains(t, schemes, "cookieAuth")

	paths, ok := doc["paths"].(map[string]any)
	require.True(t, ok)

	ops := map[string]struct{}{}
	for _, rawItem := range paths {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		for _, m := range httpMethods {
			if op, ok := item[m].(map[string]any); ok {
				if id, ok := op["operationId"].(string); ok {
					ops[id] = struct{}{}
				}
			}
		}
	}

	// Included API-key operations.
	assert.Contains(t, ops, "GetMe")
	assert.Contains(t, ops, "GetContestScoreboard")
	assert.Contains(t, ops, "ListContestSubmissions")
	assert.Contains(t, ops, "CreateSubmission")
	assert.Contains(t, ops, "CreateOutputsSubmission")
	assert.Contains(t, ops, "GetProblemDraft")

	// Excluded cookie-only operations.
	assert.NotContains(t, ops, "GetContestProblem")
	assert.NotContains(t, ops, "DeleteContest")
	assert.NotContains(t, ops, "DeleteProblem")
	assert.NotContains(t, ops, "AdminSetPassword")
	assert.NotContains(t, ops, "CreateMyAPIKey")
}

func TestDocsHandlerServesScalarAndSpec(t *testing.T) {
	h := NewHandler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/docs", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "@scalar/api-reference")
	assert.Contains(t, rr.Body.String(), "/api/docs/openapi.json")

	rrJSON := httptest.NewRecorder()
	h.ServeHTTP(rrJSON, httptest.NewRequest(http.MethodGet, "/api/docs/openapi.json", nil))
	require.Equal(t, http.StatusOK, rrJSON.Code)
	assert.Contains(t, rrJSON.Header().Get("Content-Type"), "application/json")
}
