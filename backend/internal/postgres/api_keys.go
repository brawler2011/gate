package postgres

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/identity"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

type APIKeysRepo struct {
	queries *sqlc.Queries
}

func NewAPIKeysRepo(p *pgxpool.Pool) *APIKeysRepo {
	return &APIKeysRepo{queries: sqlc.New(p)}
}

func (r *APIKeysRepo) GetAPIKeyByHash(ctx context.Context, keyHash string) (identitymodel.APIKey, accessmodel.User, error) {
	row, err := r.queries.GetAPIKeyByHash(ctx, keyHash)
	if err != nil {
		return identitymodel.APIKey{}, accessmodel.User{}, dbError("get api key by hash", err)
	}
	return r.resolveActor(ctx, mapAPIKey(row, nil))
}

func (r *APIKeysRepo) GetAPIKeyByIDWithActor(ctx context.Context, id uuid.UUID) (identitymodel.APIKey, accessmodel.User, error) {
	row, err := r.queries.GetAPIKeyByID(ctx, id)
	if err != nil {
		return identitymodel.APIKey{}, accessmodel.User{}, dbError("get api key by id", err)
	}
	return r.resolveActor(ctx, mapAPIKey(row, nil))
}

func (r *APIKeysRepo) resolveActor(ctx context.Context, key identitymodel.APIKey) (identitymodel.APIKey, accessmodel.User, error) {
	if key.OrganizationID != nil {
		return key, key.OrganizationActor(), nil
	}
	user, err := r.queries.GetUserById(ctx, *key.UserID)
	if err != nil {
		return identitymodel.APIKey{}, accessmodel.User{}, dbError("load API key user", err)
	}
	return key, mapUserToModel(user), nil
}

func (r *APIKeysRepo) TouchAPIKeyLastUsed(ctx context.Context, id uuid.UUID) error {
	if err := r.queries.TouchAPIKeyLastUsed(ctx, id); err != nil {
		return dbError("touch api key last_used_at", err)
	}
	return nil
}

func (r *APIKeysRepo) GetOrganizationIDByLogin(ctx context.Context, login string) (uuid.UUID, error) {
	org, err := r.queries.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return uuid.Nil(), dbError("get organization by login", err)
	}
	return org.ID, nil
}

func (r *APIKeysRepo) ListPersonalAPIKeys(ctx context.Context, userID uuid.UUID) ([]identitymodel.APIKey, error) {
	rows, err := r.queries.ListPersonalAPIKeys(ctx, userID)
	if err != nil {
		return nil, dbError("list personal api keys", err)
	}
	keys := make([]identitymodel.APIKey, len(rows))
	for i, row := range rows {
		keys[i] = mapAPIKey(sqlc.ApiKey{
			ID:              row.ID,
			UserID:          row.UserID,
			OrganizationID:  row.OrganizationID,
			CreatedByUserID: row.CreatedByUserID,
			Name:            row.Name,
			Prefix:          row.Prefix,
			KeyHash:         row.KeyHash,
			Scopes:          row.Scopes,
			ExpiresAt:       row.ExpiresAt,
			LastUsedAt:      row.LastUsedAt,
			RevokedAt:       row.RevokedAt,
			CreatedAt:       row.CreatedAt,
		}, row.CreatedByUsername)
	}
	return keys, nil
}

func (r *APIKeysRepo) ListOrganizationAPIKeys(ctx context.Context, orgID uuid.UUID) ([]identitymodel.APIKey, error) {
	rows, err := r.queries.ListOrganizationAPIKeys(ctx, orgID)
	if err != nil {
		return nil, dbError("list organization api keys", err)
	}
	keys := make([]identitymodel.APIKey, len(rows))
	for i, row := range rows {
		keys[i] = mapAPIKey(sqlc.ApiKey{
			ID:              row.ID,
			UserID:          row.UserID,
			OrganizationID:  row.OrganizationID,
			CreatedByUserID: row.CreatedByUserID,
			Name:            row.Name,
			Prefix:          row.Prefix,
			KeyHash:         row.KeyHash,
			Scopes:          row.Scopes,
			ExpiresAt:       row.ExpiresAt,
			LastUsedAt:      row.LastUsedAt,
			RevokedAt:       row.RevokedAt,
			CreatedAt:       row.CreatedAt,
		}, row.CreatedByUsername)
	}
	return keys, nil
}

func NewAPIKeyTransactions(pool *pgxpool.Pool) identity.APIKeyTransactions {
	return transactions[identity.APIKeyTxStore]{
		pool:         pool,
		serializable: true,
		bind:         func(q *sqlc.Queries) identity.APIKeyTxStore { return &apiKeyTxStore{q: q} },
	}
}

type apiKeyTxStore struct {
	q *sqlc.Queries
}

func (s *apiKeyTxStore) Access() access.Loader {
	return commandAccess(s.q)
}

func (s *apiKeyTxStore) LockUser(ctx context.Context, id uuid.UUID) error {
	if _, err := s.q.LockUser(ctx, id); err != nil {
		return dbError("lock user", err)
	}
	return nil
}

func (s *apiKeyTxStore) GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error) {
	u, err := s.q.GetUserById(ctx, id)
	if err != nil {
		return accessmodel.User{}, dbError("get user by id", err)
	}
	return mapUserToModel(u), nil
}

func (s *apiKeyTxStore) GetOrganizationIDByLogin(ctx context.Context, login string) (uuid.UUID, error) {
	org, err := s.q.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return uuid.Nil(), dbError("get organization by login", err)
	}
	return org.ID, nil
}

func (s *apiKeyTxStore) CountActivePersonalAPIKeys(ctx context.Context, userID uuid.UUID) (int32, error) {
	n, err := s.q.CountActivePersonalAPIKeys(ctx, userID)
	if err != nil {
		return 0, dbError("count active personal api keys", err)
	}
	return n, nil
}

func (s *apiKeyTxStore) CountActiveOrganizationAPIKeys(ctx context.Context, orgID uuid.UUID) (int32, error) {
	n, err := s.q.CountActiveOrganizationAPIKeys(ctx, orgID)
	if err != nil {
		return 0, dbError("count active organization api keys", err)
	}
	return n, nil
}

func (s *apiKeyTxStore) CreateAPIKey(ctx context.Context, params identitymodel.CreateAPIKeyParams) (identitymodel.APIKey, error) {
	scopes := make([]string, len(params.Scopes))
	for i, sc := range params.Scopes {
		scopes[i] = string(sc)
	}
	row, err := s.q.CreateAPIKey(ctx, sqlc.CreateAPIKeyParams{
		ID:              params.ID,
		UserID:          params.UserID,
		OrganizationID:  params.OrganizationID,
		CreatedByUserID: params.CreatedByUserID,
		Name:            params.Name,
		Prefix:          params.Prefix,
		KeyHash:         params.KeyHash,
		Scopes:          scopes,
		ExpiresAt:       params.ExpiresAt,
	})
	if err != nil {
		return identitymodel.APIKey{}, dbError("create api key", err)
	}
	return mapAPIKey(row, nil), nil
}

func (s *apiKeyTxStore) GetAPIKeyByID(ctx context.Context, id uuid.UUID) (identitymodel.APIKey, error) {
	row, err := s.q.GetAPIKeyByID(ctx, id)
	if err != nil {
		return identitymodel.APIKey{}, dbError("get api key by id", err)
	}
	return mapAPIKey(row, nil), nil
}

func (s *apiKeyTxStore) RevokeAPIKey(ctx context.Context, id uuid.UUID) error {
	if err := s.q.RevokeAPIKey(ctx, id); err != nil {
		return dbError("revoke api key", err)
	}
	return nil
}

func mapAPIKey(row sqlc.ApiKey, createdByUsername *string) identitymodel.APIKey {
	scopes := make([]identitymodel.APIKeyScope, len(row.Scopes))
	for i, s := range row.Scopes {
		scopes[i] = identitymodel.APIKeyScope(s)
	}
	return identitymodel.APIKey{
		ID:                row.ID,
		UserID:            row.UserID,
		OrganizationID:    row.OrganizationID,
		CreatedByUserID:   row.CreatedByUserID,
		CreatedByUsername: createdByUsername,
		Name:              row.Name,
		Prefix:            row.Prefix,
		Scopes:            scopes,
		ExpiresAt:         row.ExpiresAt,
		LastUsedAt:        row.LastUsedAt,
		RevokedAt:         row.RevokedAt,
		CreatedAt:         row.CreatedAt,
	}
}

// auditActor stores the key itself for organization actions, never its issuer.
func auditActor(ctx context.Context, userID uuid.UUID) (user, key *uuid.UUID) {
	if k := accessmodel.UserFromContext(ctx).OrganizationKey; k != nil {
		return nil, &k.ID
	}
	return &userID, nil
}
