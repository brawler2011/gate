package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/ogen-go/ogen/ogenerrors"
)

type contextKey string

const sessionKey contextKey = "session"
const apiKeyKey contextKey = "api_key"
const authenticationErrorKey contextKey = "authentication_error"

type bearerAttemptKey struct{}

const sessionCookieName = "session_id"

func extractBearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return "", false
	}
	return strings.TrimSpace(header[7:]), true
}

// onError answers infrastructure failures; invalid credentials leave the request unauthenticated.
func AuthMiddleware(authUC AuthUC, apiKeyAuth APIKeyAuthUC, onError corev1.ErrorHandler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Capabilities and other authenticated projections must never enter shared caches.
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Add("Vary", "Cookie")
			w.Header().Add("Vary", "Authorization")
			ctx := accessmodel.WithReadTime(r.Context(), time.Now().UTC())
			r = r.WithContext(ctx)

			if token, ok := extractBearerToken(r); ok {
				ctx = context.WithValue(ctx, bearerAttemptKey{}, true)
				if apiKeyAuth == nil || token == "" {
					ctx = context.WithValue(ctx, authenticationErrorKey, pkg.ErrUnauthenticated)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				key, user, err := apiKeyAuth.AuthenticateAPIKey(ctx, token)
				if err != nil {
					if !errors.Is(err, pkg.ErrUnauthenticated) {
						onError(ctx, w, r, fmt.Errorf("authenticate api key: %w", err))
						return
					}
					ctx = context.WithValue(ctx, authenticationErrorKey, err)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				ctx = context.WithValue(ctx, apiKeyKey, key)
				ctx = accessmodel.WithUser(ctx, user)
				SetActor(ctx, user.Id, "api_key")
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			cookie, err := r.Cookie(sessionCookieName)
			if err != nil || cookie.Value == "" {
				next.ServeHTTP(w, r)
				return
			}

			sessionID, err := uuid.Parse(cookie.Value)
			if err != nil {
				logging.Component("auth").WarnContext(ctx, "malformed session cookie")
				r = r.WithContext(context.WithValue(ctx, authenticationErrorKey, pkg.ErrUnauthenticated))
				next.ServeHTTP(w, r)
				return
			}

			user, err := authUC.Authenticate(ctx, sessionID)
			if err != nil {
				if !errors.Is(err, pkg.ErrUnauthenticated) {
					onError(ctx, w, r, fmt.Errorf("authenticate session: %w", err))
					return
				}
				r = r.WithContext(context.WithValue(ctx, authenticationErrorKey, err))
				next.ServeHTTP(w, r)
				return
			}

			session := identitymodel.Session{
				ID:     sessionID,
				UserID: user.Id,
			}

			ctx = context.WithValue(ctx, sessionKey, session)
			ctx = accessmodel.WithUser(ctx, user)
			SetActor(ctx, user.Id, "session")

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetSession(ctx context.Context) (identitymodel.Session, error) {
	session, ok := ctx.Value(sessionKey).(identitymodel.Session)
	if !ok {
		return identitymodel.Session{}, pkg.Wrap(pkg.ErrUnauthenticated, nil, "no session in context")
	}
	return session, nil
}

func GetAPIKey(ctx context.Context) (identitymodel.APIKey, bool) {
	key, ok := ctx.Value(apiKeyKey).(identitymodel.APIKey)
	return key, ok
}

func IsBearerAuthAttempted(ctx context.Context) bool {
	attempted, _ := ctx.Value(bearerAttemptKey{}).(bool)
	return attempted
}

type SecurityHandler struct {
	limiter      *ratelimit.Limiter
	defaultLimit int64
	limits       map[corev1.OperationName]int64
}

func NewSecurityHandler(defaultLimit int64, limits map[corev1.OperationName]int64, limiter *ratelimit.Limiter) *SecurityHandler {
	return &SecurityHandler{defaultLimit: defaultLimit, limits: limits, limiter: limiter}
}

func (s *SecurityHandler) applyRequestLimit(ctx context.Context, operationName corev1.OperationName, r *http.Request) error {
	SetRoute(ctx, r.Pattern)
	limit, ok := s.limits[operationName]
	if !ok {
		limit = s.defaultLimit
	}
	if r.ContentLength > limit {
		return &http.MaxBytesError{Limit: limit}
	}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = http.MaxBytesReader(nil, r.Body, limit)
	}
	return nil
}

func (s *SecurityHandler) HandleCookieAuth(ctx context.Context, operationName corev1.OperationName, auth corev1.CookieAuth) (context.Context, error) {
	if err := s.applyRequestLimit(ctx, operationName, auth.Request); err != nil {
		return ctx, err
	}

	if _, isAPIKey := GetAPIKey(ctx); isAPIKey {
		if _, allowed := RequiredAPIKeyScope(operationName); allowed {
			return ctx, ogenerrors.ErrSkipServerSecurity
		}
		return ctx, pkg.Wrap(pkg.ErrForbidden, nil, "this endpoint is not available with API key authentication")
	}
	if IsBearerAuthAttempted(ctx) {
		if err := AuthenticationError(ctx); err != nil {
			return ctx, err
		}
		return ctx, pkg.ErrUnauthenticated
	}

	// AuthMiddleware resolved the session. Only operations with anonymous access accept a skipped scheme.
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return ctx, ogenerrors.ErrSkipServerSecurity
	}
	switch operationName {
	case corev1.ImportContestSubmissionOperation:
		return ctx, pkg.Wrap(pkg.ErrForbidden, nil, "this operation requires an organization API key")
	case corev1.CreateSubmissionOperation, corev1.CreateOutputsSubmissionOperation:
		if err := s.limiter.Submission(ctx, user.Id); err != nil {
			return ctx, err
		}
	case corev1.CreatePostOperation,
		corev1.PatchPostByIdOperation,
		corev1.DeletePostByIdOperation,
		corev1.ListSubmissionsOperation,
		corev1.AdminChangeEmailOperation,
		corev1.AdminSetPasswordOperation,
		corev1.AdminSendPasswordResetOperation,
		corev1.AdminResendVerificationOperation,
		corev1.GetAdminStatusOperation:
		if !user.IsAdmin() {
			return ctx, pkg.ErrForbidden
		}
	}
	return ctx, nil
}

func (s *SecurityHandler) HandleBearerAuth(ctx context.Context, operationName corev1.OperationName, auth corev1.BearerAuth) (context.Context, error) {
	if err := s.applyRequestLimit(ctx, operationName, auth.Request); err != nil {
		return ctx, err
	}
	if IsBearerAuthAttempted(ctx) {
		if err := AuthenticationError(ctx); err != nil {
			return ctx, err
		}
	}
	key, ok := GetAPIKey(ctx)
	if !ok {
		return ctx, ogenerrors.ErrSkipServerSecurity
	}
	if key.OrganizationID != nil {
		switch operationName {
		case corev1.GetMeOperation, corev1.CreateProblemOperation, corev1.ForkProblemOperation, corev1.StartProblemImportOperation, corev1.GetProblemImportOperation, corev1.CreateContestOperation:
			return ctx, pkg.Wrap(pkg.ErrForbidden, nil, "this operation requires a personal account")
		}
	} else if operationName == corev1.ImportContestSubmissionOperation {
		return ctx, pkg.Wrap(pkg.ErrForbidden, nil, "this operation requires an organization API key")
	}
	requiredScope, allowed := RequiredAPIKeyScope(operationName)
	if !allowed {
		return ctx, pkg.Wrap(pkg.ErrForbidden, nil, "this endpoint is not available with API key authentication")
	}
	if requiredScope != "" && !key.HasScope(requiredScope) {
		return ctx, pkg.Wrap(pkg.ErrForbidden, nil, fmt.Sprintf("API key is missing required scope %q", requiredScope))
	}
	return ctx, nil
}

// Public observers must not downgrade invalid or expired sessions to guests.
func AuthenticationError(ctx context.Context) error {
	err, _ := ctx.Value(authenticationErrorKey).(error)
	return err
}

// APIKeyOnly rejects session cookies before attempting authentication.
func APIKeyOnly(keys APIKeyAuthUC, onError corev1.ErrorHandler, next http.Handler) http.Handler {
	reject := func(w http.ResponseWriter) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "A valid Bearer gate_ API key is required", http.StatusUnauthorized)
	}
	auth := AuthMiddleware(nil, keys, onError)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := GetAPIKey(r.Context()); !ok {
			reject(w)
			return
		}
		next.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := extractBearerToken(r)
		if !ok || !strings.HasPrefix(token, identitymodel.APIKeyPrefix) || len(r.Header.Values("Authorization")) != 1 {
			reject(w)
			return
		}
		auth.ServeHTTP(w, r)
	})
}
