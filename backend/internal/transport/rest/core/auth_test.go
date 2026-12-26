package core

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cookieIdentityStub struct {
	AuthUC
	user      accessmodel.User
	sessionID uuid.UUID
	err       error
	loggedOut uuid.UUID
}

func (s *cookieIdentityStub) Register(context.Context, string, string, string) (accessmodel.User, error) {
	return s.user, s.err
}

func (s *cookieIdentityStub) Login(context.Context, string, string) (accessmodel.User, uuid.UUID, error) {
	return s.user, s.sessionID, s.err
}

func (s *cookieIdentityStub) CompleteAccountSetup(context.Context, string, string, string, string) (accessmodel.User, uuid.UUID, error) {
	return s.user, s.sessionID, s.err
}

func (s *cookieIdentityStub) VerifyEmail(context.Context, string) (accessmodel.User, uuid.UUID, error) {
	return s.user, s.sessionID, s.err
}

func (s *cookieIdentityStub) ChangePassword(context.Context, uuid.UUID, string, string) (uuid.UUID, error) {
	return s.sessionID, s.err
}

func (s *cookieIdentityStub) Logout(_ context.Context, sessionID uuid.UUID) error {
	s.loggedOut = sessionID
	return s.err
}

func (s *cookieIdentityStub) ResetPassword(context.Context, string, string) error {
	return s.err
}

func (s *cookieIdentityStub) Authenticate(context.Context, uuid.UUID) (accessmodel.User, error) {
	return s.user, nil
}

func assertSessionCookie(t *testing.T, header, value string, maxAge int, secure bool) {
	t.Helper()
	cookie, err := http.ParseSetCookie(header)
	require.NoError(t, err)
	assert.Equal(t, "session_id", cookie.Name)
	assert.Equal(t, value, cookie.Value)
	assert.Equal(t, "/", cookie.Path)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, secure, cookie.Secure)
	assert.Equal(t, maxAge, cookie.MaxAge)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.Empty(t, cookie.Domain)
	assert.True(t, cookie.Expires.IsZero())
}

func TestAuthHTTPCookies(t *testing.T) {
	for _, secure := range []bool{false, true} {
		for _, transport := range []struct {
			name, scheme, forwarded string
		}{
			{"http", "http", ""},
			{"tls", "https", ""},
			{"proxy_https", "http", "https"},
			{"proxy_http", "https", "http"},
		} {
			for _, operation := range []struct {
				name, path, body string
				cookie           bool
				clear            bool
				noSession        bool
				failure          bool
			}{
				{name: "setup", path: "/auth/complete-setup", body: `{"identifier":"cookieuser","current_password":"password123","new_password":"password456"}`, cookie: true},
				{name: "login", path: "/auth/login", body: `{"identifier":"cookieuser","password":"password123"}`, cookie: true},
				{name: "change", path: "/users/me/change-password", body: `{"old_password":"password123","new_password":"password456"}`, cookie: true},
				{name: "verify", path: "/auth/verify-email", body: `{"token":"token"}`, cookie: true},
				{name: "verify_without_session", path: "/auth/verify-email", body: `{"token":"token"}`, noSession: true},
				{name: "logout", path: "/auth/logout", cookie: true, clear: true},
				{name: "logout_without_auth", path: "/auth/logout", cookie: true, clear: true, noSession: true},
				{name: "reset", path: "/auth/reset-password", body: `{"token":"token","password":"password456"}`},
				{name: "register", path: "/auth/register", body: `{"username":"cookieuser","email":"cookie@example.com","password":"password123"}`},
				{name: "login_error", path: "/auth/login", body: `{"identifier":"cookieuser","password":"password123"}`, failure: true},
				{name: "change_error", path: "/users/me/change-password", body: `{"old_password":"password123","new_password":"password456"}`, failure: true},
				{name: "verify_error", path: "/auth/verify-email", body: `{"token":"token"}`, failure: true},
				{name: "reset_error", path: "/auth/reset-password", body: `{"token":"token","password":"password456"}`, failure: true},
			} {
				t.Run(map[bool]string{false: "local", true: "secure"}[secure]+"/"+transport.name+"/"+operation.name, func(t *testing.T) {
					identity := &cookieIdentityStub{user: accessmodel.User{Kind: accessmodel.UserKindPersonal, Id: uuid.New(), Role: accessmodel.UserRoleUser}, sessionID: uuid.New()}
					if operation.noSession {
						identity.sessionID = uuid.Nil()
					}
					if operation.failure {
						identity.err = pkg.ErrInvalid
					}
					h := NewCoreServer(Services{Auth: identity}, secure)
					server, err := corev1.NewServer(h, middleware.NewSecurityHandler(DefaultRequestBodyLimit, nil, nil), corev1.WithErrorHandler(middleware.ResponseErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil)))))
					require.NoError(t, err)
					req := httptest.NewRequest(http.MethodPost, transport.scheme+"://example.com"+operation.path, strings.NewReader(operation.body))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("X-Forwarded-Proto", transport.forwarded)
					req.Header.Set("Forwarded", "proto="+transport.forwarded)
					if !operation.noSession {
						req.AddCookie(&http.Cookie{Name: "session_id", Value: uuid.New().String()})
					}
					rr := httptest.NewRecorder()
					middleware.AuthMiddleware(identity, nil, middleware.ResponseErrorHandler(slog.Default()))(server).ServeHTTP(rr, req)
					status := http.StatusOK
					if operation.failure {
						status = http.StatusBadRequest
					}
					require.Equal(t, status, rr.Code, rr.Body.String())
					if !operation.cookie {
						assert.Empty(t, rr.Header().Values("Set-Cookie"))
						return
					}
					require.Len(t, rr.Header().Values("Set-Cookie"), 1)
					value, maxAge := identity.sessionID.String(), 7*24*60*60
					if operation.clear {
						value, maxAge = "", -1
					}
					assertSessionCookie(t, rr.Header().Get("Set-Cookie"), value, maxAge, secure)
				})
			}
		}
	}
}

func TestSetupRequiredResponse(t *testing.T) {
	response := middleware.NewProblem(context.Background(), pkg.ErrPasswordChangeRequired)
	require.Equal(t, http.StatusForbidden, response.StatusCode)
	require.Equal(t, corev1.ErrorCodePasswordChangeRequired, response.Response.Code)
}
