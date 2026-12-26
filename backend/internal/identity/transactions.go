package identity

import (
	"bytes"
	"context"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
)

type IdentityTxStore interface {
	LockUser(context.Context, uuid.UUID) error
	CreateUser(ctx context.Context, params identitymodel.CreateUserParams) error
	GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error)
	GetUserByUsername(ctx context.Context, username string) (accessmodel.User, error)
	GetUserByUsernameOrEmail(ctx context.Context, identifier string) (accessmodel.User, error)
	UpdateUser(ctx context.Context, params identitymodel.UpdateUserParams) error
	SetUserAvatar(ctx context.Context, id uuid.UUID, avatarURL *string) error
	SetUserEmailVerified(ctx context.Context, id uuid.UUID, isVerified bool) error
	CompleteUserSetup(context.Context, uuid.UUID, string) error
	UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error
	UpdateUserEmail(ctx context.Context, id uuid.UUID, email string, isVerified bool) error
	ClaimTemporaryUser(ctx context.Context, id, claimedByUserID uuid.UUID, claimedAt time.Time) error
	ListUserContestMemberships(ctx context.Context, userID uuid.UUID) ([]contestsmodel.UserContestMembership, error)
	AddContestMemberIfNotExists(ctx context.Context, contestID, userID uuid.UUID, role accessmodel.ContestRole) error
	CreateSession(ctx context.Context, sessionID uuid.UUID, userID uuid.UUID, expiresAt time.Time) error
	DeleteSession(ctx context.Context, sessionID uuid.UUID) error
	DeleteSessionsByUserID(ctx context.Context, userID uuid.UUID) error
	UpdateSessionExpiry(ctx context.Context, sessionID uuid.UUID, expiresAt time.Time) error
	CleanupExpiredSessions(ctx context.Context, hardLimitCutoff time.Time) error
	CreateAuthToken(ctx context.Context, params identitymodel.CreateAuthTokenParams) error
	GetAuthTokenByHash(ctx context.Context, tokenHash string, tokenType identitymodel.AuthTokenType) (identitymodel.AuthToken, error)
	DeleteAuthToken(ctx context.Context, id uuid.UUID) error
	DeleteAuthTokensByUserIdAndType(ctx context.Context, userID uuid.UUID, tokenType identitymodel.AuthTokenType) error
	CleanupExpiredAuthTokens(ctx context.Context) error
}

type IdentityTransactions interface {
	Within(context.Context, func(IdentityTxStore) error) error
}

// Authorize from locked accounts rather than the HTTP snapshot; lock actor and target in stable order.
func withinAccount(ctx context.Context, transactions IdentityTransactions, target uuid.UUID, adminOnly bool, fn func(IdentityTxStore) error) error {
	actor := accessmodel.UserFromContext(ctx)
	if actor.IsGuest() {
		return pkg.ErrUnauthenticated
	}
	return transactions.Within(ctx, func(store IdentityTxStore) error {
		if err := lockAccounts(ctx, store, actor.Id, target); err != nil {
			return err
		}
		current, err := store.GetUserById(ctx, actor.Id)
		if err != nil {
			return err
		}
		if current.IsExpired() {
			return pkg.ErrUnauthenticated
		}
		if adminOnly || target != actor.Id {
			if !current.IsAdmin() {
				return pkg.ErrForbidden
			}
		}
		return fn(store)
	})
}

func lockAccounts(ctx context.Context, store IdentityTxStore, actor, target uuid.UUID) error {
	ids := []uuid.UUID{actor}
	if target != uuid.Nil() && target != actor {
		if bytes.Compare(target[:], actor[:]) < 0 {
			ids = []uuid.UUID{target, actor}
		} else {
			ids = append(ids, target)
		}
	}
	for _, id := range ids {
		if err := store.LockUser(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
