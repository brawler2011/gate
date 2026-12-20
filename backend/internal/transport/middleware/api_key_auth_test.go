package middleware

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/contracts"
	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type apiKeyAuthFunc func(context.Context, string) (identitymodel.APIKey, accessmodel.User, error)

func (f apiKeyAuthFunc) AuthenticateAPIKey(ctx context.Context, raw string) (identitymodel.APIKey, accessmodel.User, error) {
	return f(ctx, raw)
}

func TestOpenAPIBearerAuthMatchesScopeMap(t *testing.T) {
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(contracts.CoreOpenAPIYAML, &doc))

	paths, ok := doc["paths"].(map[string]any)
	require.True(t, ok)

	methods := []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
	specOps := map[corev1.OperationName]struct{}{}
	for _, rawItem := range paths {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		for method, rawOp := range item {
			if !slices.Contains(methods, method) {
				continue
			}
			op, ok := rawOp.(map[string]any)
			if !ok {
				continue
			}
			sec, ok := op["security"].([]any)
			if !ok {
				continue
			}
			hasBearer := false
			for _, entry := range sec {
				if m, ok := entry.(map[string]any); ok {
					if _, exists := m["bearerAuth"]; exists {
						hasBearer = true
						break
					}
				}
			}
			if hasBearer {
				opID, _ := op["operationId"].(string)
				require.NotEmpty(t, opID)
				specOps[corev1.OperationName(opID)] = struct{}{}
			}
		}
	}

	require.Len(t, apiKeyOperationScopes, len(specOps), "OpenAPI bearerAuth operations and apiKeyOperationScopes must stay in sync")
	for op := range specOps {
		_, ok := apiKeyOperationScopes[op]
		assert.True(t, ok, "operation %s has bearerAuth in OpenAPI but is missing from apiKeyOperationScopes", op)
	}
	for op := range apiKeyOperationScopes {
		_, ok := specOps[op]
		assert.True(t, ok, "operation %s is in apiKeyOperationScopes but lacks bearerAuth in OpenAPI", op)
	}
}

func TestAPIKeySecurityEnforcement(t *testing.T) {
	user := accessmodel.User{Id: uuid.New(), Username: "teacher", Role: accessmodel.UserRoleUser}
	key := identitymodel.APIKey{
		ID:        uuid.New(),
		UserID:    &user.Id,
		Name:      "Monitor bot",
		Prefix:    "gate_a1b2c3d4",
		Scopes:    []identitymodel.APIKeyScope{identitymodel.APIKeyScopeContestsRead},
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}
	sh := NewSecurityHandler(1<<20, nil, nil)

	ctxWithKey := context.WithValue(context.Background(), apiKeyKey, key)
	ctxWithKey = accessmodel.WithUser(ctxWithKey, user)
	req := httptest.NewRequest(http.MethodGet, "/api/contests", nil)

	// Allowed operation with matching scope: HandleCookieAuth skips to HandleBearerAuth, which succeeds.
	_, err := sh.HandleCookieAuth(ctxWithKey, corev1.GetContestScoreboardOperation, corev1.CookieAuth{Request: req})
	require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity)
	_, err = sh.HandleBearerAuth(ctxWithKey, corev1.GetContestScoreboardOperation, corev1.BearerAuth{Request: req})
	require.NoError(t, err)

	// GetMe requires no specific scope.
	_, err = sh.HandleBearerAuth(ctxWithKey, corev1.GetMeOperation, corev1.BearerAuth{Request: req})
	require.NoError(t, err)

	// Missing scope is forbidden.
	_, err = sh.HandleBearerAuth(ctxWithKey, corev1.UpdateContestOperation, corev1.BearerAuth{Request: req})
	require.ErrorIs(t, err, pkg.ErrForbidden)

	// Cookie-only endpoints (submit, participant statement, delete, admin, key management) are always forbidden.
	for _, op := range []corev1.OperationName{
		corev1.CreateSubmissionOperation,
		corev1.GetContestProblemOperation,
		corev1.DeleteContestOperation,
		corev1.DeleteProblemOperation,
		corev1.AdminSetPasswordOperation,
		corev1.CreateMyAPIKeyOperation,
		corev1.CreateOrganizationAPIKeyOperation,
	} {
		_, err := sh.HandleCookieAuth(ctxWithKey, op, corev1.CookieAuth{Request: req})
		require.ErrorIs(t, err, pkg.ErrForbidden, "expected cookie-only operation %s to reject API key", op)
	}
}

func TestBearerAuthDoesNotFallbackToCookieOrGuest(t *testing.T) {
	cookieCalled := false
	cookieAuth := authFunc(func(context.Context, uuid.UUID) (accessmodel.User, error) {
		cookieCalled = true
		return accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser}, nil
	})
	keyAuth := apiKeyAuthFunc(func(context.Context, string) (identitymodel.APIKey, accessmodel.User, error) {
		return identitymodel.APIKey{}, accessmodel.User{}, pkg.ErrUnauthenticated
	})

	sh := NewSecurityHandler(1<<20, nil, nil)
	h := AuthMiddleware(cookieAuth, keyAuth, ResponseErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil))))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := sh.HandleCookieAuth(r.Context(), corev1.GetContestOperation, corev1.CookieAuth{Request: r})
		assert.ErrorIs(t, err, pkg.ErrUnauthenticated)
		w.WriteHeader(http.StatusUnauthorized)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/contests", nil)
	req.Header.Set("Authorization", "Bearer gate_invalid_secret")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: uuid.New().String()})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	assert.False(t, cookieCalled, "Bearer auth must never fall back to session cookie")
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}
