package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/ogen-go/ogen/ogenerrors"
)

type contextKey string

const sessionKey contextKey = "session"
const authenticationErrorKey contextKey = "authentication_error"

const sessionCookieName = "session_id"

// onError answers infrastructure failures; an invalid session only leaves the request unauthenticated.
func AuthMiddleware(authUC AuthUC, onError corev1.ErrorHandler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Capabilities and other authenticated projections must never enter shared caches.
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Add("Vary", "Cookie")
			ctx := accessmodel.WithReadTime(r.Context(), time.Now().UTC())
			r = r.WithContext(ctx)

			cookie, err := r.Cookie(sessionCookieName)
			if err != nil || cookie.Value == "" {
				next.ServeHTTP(w, r)
				return
			}

			sessionID, err := uuid.Parse(cookie.Value)
			if err != nil {
				slog.WarnContext(ctx, "malformed session cookie")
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

type SecurityHandler struct {
	limiter      *ratelimit.Limiter
	defaultLimit int64
	limits       map[corev1.OperationName]int64
}

func NewSecurityHandler(defaultLimit int64, limits map[corev1.OperationName]int64, limiter *ratelimit.Limiter) *SecurityHandler {
	return &SecurityHandler{defaultLimit: defaultLimit, limits: limits, limiter: limiter}
}

func (s *SecurityHandler) HandleCookieAuth(ctx context.Context, operationName corev1.OperationName, auth corev1.CookieAuth) (context.Context, error) {
	r := auth.Request
	if state, ok := ctx.Value(requestLogKey{}).(*requestLog); ok {
		state.route = r.Pattern
	}
	limit, ok := s.limits[operationName]
	if !ok {
		limit = s.defaultLimit
	}
	if r.ContentLength > limit {
		return ctx, &http.MaxBytesError{Limit: limit}
	}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = http.MaxBytesReader(nil, r.Body, limit)
	}

	// AuthMiddleware resolved the session. Only operations with anonymous access accept a skipped scheme.
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return ctx, ogenerrors.ErrSkipServerSecurity
	}
	switch operationName {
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

// Public observers must not downgrade invalid or expired sessions to guests.
func AuthenticationError(ctx context.Context) error {
	err, _ := ctx.Value(authenticationErrorKey).(error)
	return err
}
