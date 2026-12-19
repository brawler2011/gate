package observer

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type apiKeyStub struct {
	key  identitymodel.APIKey
	user accessmodel.User
}

func (s *apiKeyStub) AuthenticateAPIKey(_ context.Context, raw string) (identitymodel.APIKey, accessmodel.User, error) {
	if raw != "gate_test_token" {
		return identitymodel.APIKey{}, accessmodel.User{}, pkg.ErrUnauthenticated
	}
	return s.key, s.user, nil
}

func (s *apiKeyStub) ValidateAPIKey(_ context.Context, keyID uuid.UUID) (accessmodel.User, time.Time, error) {
	if keyID != s.key.ID {
		return accessmodel.User{}, time.Time{}, pkg.ErrUnauthenticated
	}
	return s.user, s.key.ExpiresAt, nil
}

func TestWebSocketAPIKeyScopeAndRevocation(t *testing.T) {
	botUser := accessmodel.User{Id: uuid.New(), Username: "bot_1234", Role: accessmodel.UserRoleUser, IsBot: true}
	key := identitymodel.APIKey{
		ID:        uuid.New(),
		UserID:    botUser.Id,
		Name:      "Monitor bot",
		Prefix:    "gate_test",
		Scopes:    []identitymodel.APIKeyScope{identitymodel.APIKeyScopeContestsRead},
		ExpiresAt: time.Now().Add(time.Hour),
	}
	keyStub := &apiKeyStub{key: key, user: botUser}
	accessS := &accessStub{
		user: botUser,
		role: accessmodel.ContestModerator,
		contest: contestsmodel.Contest{
			ID:             uuid.New(),
			OrganizationID: uuid.New(),
			Visibility:     contestsmodel.ContestVisibilityPrivate,
		},
	}

	hub := NewHub(accessS)
	contestsHub := NewContestsHub()
	authMW := middleware.AuthMiddleware(accessS, keyStub, middleware.ResponseErrorHandler(slog.Default()))
	obs := NewObserver(hub, contestsHub, NewImportsHub(), authMW, accessS, accessS, nil).WithAPIKeyValidator(keyStub)
	obs.AccessReady(true)

	srv := httptest.NewServer(obs.Handler())
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	headers := http.Header{"Authorization": []string{"Bearer gate_test_token"}}

	// /ws/submissions requires submissions:read -> 403 Forbidden.
	_, resp, err := websocket.DefaultDialer.Dial(wsURL+"/ws/submissions?contestId="+accessS.contest.ID.String(), headers)
	require.Error(t, err)
	require.NotNil(t, resp)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// /ws/contests requires contests:read -> 101 Switching Protocols.
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL+"/ws/contests?contestId="+accessS.contest.ID.String(), headers)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
	t.Cleanup(func() { _ = conn.Close() })

	// Revoking the API key via ListenAccess closes the active connection.
	obs.Invalidate("api_key:" + key.ID.String())
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, readErr := conn.ReadMessage()
	require.Error(t, readErr)
}
