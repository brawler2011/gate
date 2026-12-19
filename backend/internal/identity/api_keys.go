package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type APIKeysRepo interface {
	GetAPIKeyByHash(ctx context.Context, keyHash string) (identitymodel.APIKey, accessmodel.User, error)
	GetAPIKeyByIDWithUser(ctx context.Context, id uuid.UUID) (identitymodel.APIKey, accessmodel.User, error)
	TouchAPIKeyLastUsed(ctx context.Context, id uuid.UUID) error
	ListPersonalAPIKeys(ctx context.Context, userID uuid.UUID) ([]identitymodel.APIKey, error)
	ListOrganizationAPIKeys(ctx context.Context, orgID uuid.UUID) ([]identitymodel.APIKey, error)
}

type APIKeyTxStore interface {
	Access() access.Loader
	LockUser(ctx context.Context, id uuid.UUID) error
	GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error)
	CreateBotUser(ctx context.Context, id uuid.UUID, username string) error
	GetOrganizationIDByLogin(ctx context.Context, login string) (uuid.UUID, error)
	AddOrganizationMember(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole) error
	CountActivePersonalAPIKeys(ctx context.Context, userID uuid.UUID) (int32, error)
	CountActiveOrganizationAPIKeys(ctx context.Context, orgID uuid.UUID) (int32, error)
	CreateAPIKey(ctx context.Context, params identitymodel.CreateAPIKeyParams) (identitymodel.APIKey, error)
	GetAPIKeyByID(ctx context.Context, id uuid.UUID) (identitymodel.APIKey, error)
	RevokeAPIKey(ctx context.Context, id uuid.UUID) error
}

type APIKeyTransactions interface {
	Within(ctx context.Context, fn func(APIKeyTxStore) error) error
}

type OrganizationIDLookup interface {
	GetOrganizationIDByLogin(ctx context.Context, login string) (uuid.UUID, error)
}

type APIKeysUseCase struct {
	repo         APIKeysRepo
	transactions APIKeyTransactions
	access       access.Loader
	orgs         OrganizationIDLookup
}

func NewAPIKeysUseCase(repo APIKeysRepo, transactions APIKeyTransactions, accessLoader access.Loader, orgs OrganizationIDLookup) *APIKeysUseCase {
	return &APIKeysUseCase{
		repo:         repo,
		transactions: transactions,
		access:       accessLoader,
		orgs:         orgs,
	}
}

func generateAPIKeySecret() (prefix, secret, keyHash string, err error) {
	prefixBytes := make([]byte, 4)
	if _, err := rand.Read(prefixBytes); err != nil {
		return "", "", "", fmt.Errorf("generate api key prefix: %w", err)
	}
	secretBytes := make([]byte, 24)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", "", "", fmt.Errorf("generate api key secret: %w", err)
	}
	prefix = identitymodel.APIKeyPrefix + hex.EncodeToString(prefixBytes)
	secret = prefix + "_" + hex.EncodeToString(secretBytes)
	keyHash = hashAPIKey(secret)
	return prefix, secret, keyHash, nil
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (uc *APIKeysUseCase) AuthenticateAPIKey(ctx context.Context, rawToken string) (identitymodel.APIKey, accessmodel.User, error) {
	if !strings.HasPrefix(rawToken, identitymodel.APIKeyPrefix) {
		return identitymodel.APIKey{}, accessmodel.User{}, pkg.ErrUnauthenticated
	}
	key, user, err := uc.repo.GetAPIKeyByHash(ctx, hashAPIKey(rawToken))
	if err != nil {
		if errors.Is(err, pkg.ErrNotFound) {
			return identitymodel.APIKey{}, accessmodel.User{}, pkg.ErrUnauthenticated
		}
		return identitymodel.APIKey{}, accessmodel.User{}, err
	}
	now := time.Now().UTC()
	if !key.IsActive(now) || user.IsExpired() {
		return identitymodel.APIKey{}, accessmodel.User{}, pkg.ErrUnauthenticated
	}
	if err := uc.repo.TouchAPIKeyLastUsed(ctx, key.ID); err != nil {
		slog.WarnContext(ctx, "failed to update api key last_used_at", "api_key_id", key.ID, "error", err)
	}
	return key, user, nil
}

func (uc *APIKeysUseCase) ValidateAPIKey(ctx context.Context, keyID uuid.UUID) (accessmodel.User, time.Time, error) {
	key, user, err := uc.repo.GetAPIKeyByIDWithUser(ctx, keyID)
	if err != nil {
		if errors.Is(err, pkg.ErrNotFound) {
			return accessmodel.User{}, time.Time{}, pkg.ErrUnauthenticated
		}
		return accessmodel.User{}, time.Time{}, err
	}
	now := time.Now().UTC()
	if !key.IsActive(now) || user.IsExpired() {
		return accessmodel.User{}, time.Time{}, pkg.ErrUnauthenticated
	}
	return user, key.ExpiresAt, nil
}

func (uc *APIKeysUseCase) ListPersonalAPIKeys(ctx context.Context) ([]identitymodel.APIKey, error) {
	actor, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if actor.IsExpired() {
		return nil, pkg.ErrUnauthenticated
	}
	if actor.IsTemporary() || actor.IsBot {
		return nil, pkg.Wrap(pkg.ErrForbidden, nil, "this account cannot manage personal API keys")
	}
	return uc.repo.ListPersonalAPIKeys(ctx, actor.Id)
}

func (uc *APIKeysUseCase) CreatePersonalAPIKey(ctx context.Context, input identitymodel.CreateAPIKeyInput) (identitymodel.APIKey, string, error) {
	actor, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return identitymodel.APIKey{}, "", err
	}
	if err := input.NormalizeAndValidate(); err != nil {
		return identitymodel.APIKey{}, "", err
	}
	prefix, secret, keyHash, err := generateAPIKeySecret()
	if err != nil {
		return identitymodel.APIKey{}, "", err
	}
	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(input.TTLDays) * 24 * time.Hour)

	var created identitymodel.APIKey
	err = uc.transactions.Within(ctx, func(store APIKeyTxStore) error {
		if err := store.LockUser(ctx, actor.Id); err != nil {
			return err
		}
		current, err := store.GetUserById(ctx, actor.Id)
		if err != nil {
			return err
		}
		if current.IsExpired() {
			return pkg.ErrUnauthenticated
		}
		if current.IsTemporary() || current.IsBot {
			return pkg.Wrap(pkg.ErrForbidden, nil, "this account cannot create personal API keys")
		}
		activeCount, err := store.CountActivePersonalAPIKeys(ctx, current.Id)
		if err != nil {
			return err
		}
		if activeCount >= identitymodel.MaxActiveAPIKeys {
			return pkg.Wrap(pkg.ErrConflict, nil, fmt.Sprintf("maximum number of active personal API keys (%d) reached", identitymodel.MaxActiveAPIKeys))
		}
		key, err := store.CreateAPIKey(ctx, identitymodel.CreateAPIKeyParams{
			ID:              uuid.New(),
			UserID:          current.Id,
			CreatedByUserID: &current.Id,
			Name:            input.Name,
			Prefix:          prefix,
			KeyHash:         keyHash,
			Scopes:          input.Scopes,
			ExpiresAt:       expiresAt,
		})
		if err != nil {
			return err
		}
		username := current.Username
		key.CreatedByUsername = &username
		created = key
		return nil
	})
	if err != nil {
		return identitymodel.APIKey{}, "", err
	}
	return created, secret, nil
}

func (uc *APIKeysUseCase) RevokePersonalAPIKey(ctx context.Context, keyID uuid.UUID) error {
	actor, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return err
	}
	return uc.transactions.Within(ctx, func(store APIKeyTxStore) error {
		if err := store.LockUser(ctx, actor.Id); err != nil {
			return err
		}
		current, err := store.GetUserById(ctx, actor.Id)
		if err != nil {
			return err
		}
		if current.IsExpired() {
			return pkg.ErrUnauthenticated
		}
		key, err := store.GetAPIKeyByID(ctx, keyID)
		if err != nil {
			return err
		}
		if key.OrganizationID != nil || key.UserID != current.Id {
			return pkg.ErrNotFound
		}
		return store.RevokeAPIKey(ctx, keyID)
	})
}

func (uc *APIKeysUseCase) ListOrganizationAPIKeys(ctx context.Context, orgLogin string) ([]identitymodel.APIKey, error) {
	orgID, err := uc.orgs.GetOrganizationIDByLogin(ctx, orgLogin)
	if err != nil {
		return nil, err
	}
	if _, err := access.Organization(ctx, uc.access, orgID, accessmodel.OrganizationManage); err != nil {
		return nil, err
	}
	return uc.repo.ListOrganizationAPIKeys(ctx, orgID)
}

func (uc *APIKeysUseCase) CreateOrganizationAPIKey(ctx context.Context, orgLogin string, input identitymodel.CreateAPIKeyInput) (identitymodel.APIKey, string, error) {
	if err := input.NormalizeAndValidate(); err != nil {
		return identitymodel.APIKey{}, "", err
	}
	prefix, secret, keyHash, err := generateAPIKeySecret()
	if err != nil {
		return identitymodel.APIKey{}, "", err
	}
	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(input.TTLDays) * 24 * time.Hour)

	var created identitymodel.APIKey
	err = uc.transactions.Within(ctx, func(store APIKeyTxStore) error {
		orgID, err := store.GetOrganizationIDByLogin(ctx, orgLogin)
		if err != nil {
			return err
		}
		auth, err := access.Organization(ctx, store.Access(), orgID, accessmodel.OrganizationManage)
		if err != nil {
			return err
		}
		activeCount, err := store.CountActiveOrganizationAPIKeys(ctx, orgID)
		if err != nil {
			return err
		}
		if activeCount >= identitymodel.MaxActiveAPIKeys {
			return pkg.Wrap(pkg.ErrConflict, nil, fmt.Sprintf("maximum number of active organization API keys (%d) reached", identitymodel.MaxActiveAPIKeys))
		}

		// Provision an isolated bot user scoped exclusively to this organization.
		botID := uuid.New()
		botUsername := "bot_" + strings.ReplaceAll(botID.String(), "-", "")[:16]
		if err := store.CreateBotUser(ctx, botID, botUsername); err != nil {
			return err
		}
		if err := store.AddOrganizationMember(ctx, orgID, botID, accessmodel.OrganizationAdmin); err != nil {
			return err
		}

		creator, err := store.GetUserById(ctx, auth.Actor.Id)
		if err != nil {
			return err
		}
		key, err := store.CreateAPIKey(ctx, identitymodel.CreateAPIKeyParams{
			ID:              uuid.New(),
			UserID:          botID,
			OrganizationID:  &orgID,
			CreatedByUserID: &auth.Actor.Id,
			Name:            input.Name,
			Prefix:          prefix,
			KeyHash:         keyHash,
			Scopes:          input.Scopes,
			ExpiresAt:       expiresAt,
		})
		if err != nil {
			return err
		}
		username := creator.Username
		key.CreatedByUsername = &username
		created = key
		return nil
	})
	if err != nil {
		return identitymodel.APIKey{}, "", err
	}
	return created, secret, nil
}

func (uc *APIKeysUseCase) RevokeOrganizationAPIKey(ctx context.Context, orgLogin string, keyID uuid.UUID) error {
	return uc.transactions.Within(ctx, func(store APIKeyTxStore) error {
		orgID, err := store.GetOrganizationIDByLogin(ctx, orgLogin)
		if err != nil {
			return err
		}
		if _, err := access.Organization(ctx, store.Access(), orgID, accessmodel.OrganizationManage); err != nil {
			return err
		}
		key, err := store.GetAPIKeyByID(ctx, keyID)
		if err != nil {
			return err
		}
		if key.OrganizationID == nil || *key.OrganizationID != orgID {
			return pkg.ErrNotFound
		}
		return store.RevokeAPIKey(ctx, keyID)
	})
}
