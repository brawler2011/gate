package core

import (
	"context"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
)

func toCreateAPIKeyInput(req *corev1.CreateAPIKeyRequestModel) identitymodel.CreateAPIKeyInput {
	scopes := make([]identitymodel.APIKeyScope, len(req.Scopes))
	for i, s := range req.Scopes {
		scopes[i] = identitymodel.APIKeyScope(s)
	}
	return identitymodel.CreateAPIKeyInput{
		Name:    req.Name,
		Scopes:  scopes,
		TTLDays: int(req.TTLDays),
	}
}

func toAPIKeyModel(key identitymodel.APIKey) corev1.APIKeyModel {
	scopes := make([]corev1.APIKeyScope, len(key.Scopes))
	for i, s := range key.Scopes {
		scopes[i] = corev1.APIKeyScope(s)
	}
	m := corev1.APIKeyModel{
		ID:        key.ID,
		Name:      key.Name,
		Prefix:    key.Prefix,
		Scopes:    scopes,
		ExpiresAt: key.ExpiresAt,
		CreatedAt: key.CreatedAt,
	}
	if key.OrganizationID != nil {
		m.OrganizationID = corev1.NewOptUUID(*key.OrganizationID)
	}
	if key.CreatedByUsername != nil {
		m.CreatedByUsername = corev1.NewOptString(*key.CreatedByUsername)
	}
	if key.LastUsedAt != nil {
		m.LastUsedAt = corev1.NewOptDateTime(*key.LastUsedAt)
	}
	if key.RevokedAt != nil {
		m.RevokedAt = corev1.NewOptDateTime(*key.RevokedAt)
	}
	return m
}

func toListAPIKeysResponse(keys []identitymodel.APIKey) *corev1.ListAPIKeysResponseModel {
	items := make([]corev1.APIKeyModel, len(keys))
	for i, k := range keys {
		items[i] = toAPIKeyModel(k)
	}
	return &corev1.ListAPIKeysResponseModel{Items: items}
}

func (h *CoreServer) ListMyAPIKeys(ctx context.Context) (*corev1.ListAPIKeysResponseModel, error) {
	keys, err := h.APIKeys.ListPersonalAPIKeys(ctx)
	if err != nil {
		return nil, err
	}
	return toListAPIKeysResponse(keys), nil
}

func (h *CoreServer) CreateMyAPIKey(ctx context.Context, req *corev1.CreateAPIKeyRequestModel) (*corev1.CreateAPIKeyResponseModel, error) {
	key, secret, err := h.APIKeys.CreatePersonalAPIKey(ctx, toCreateAPIKeyInput(req))
	if err != nil {
		return nil, err
	}
	return &corev1.CreateAPIKeyResponseModel{
		APIKey: toAPIKeyModel(key),
		Secret: secret,
	}, nil
}

func (h *CoreServer) RevokeMyAPIKey(ctx context.Context, params corev1.RevokeMyAPIKeyParams) error {
	return h.APIKeys.RevokePersonalAPIKey(ctx, params.KeyID)
}

func (h *CoreServer) ListOrganizationAPIKeys(ctx context.Context, params corev1.ListOrganizationAPIKeysParams) (*corev1.ListAPIKeysResponseModel, error) {
	keys, err := h.APIKeys.ListOrganizationAPIKeys(ctx, params.Login)
	if err != nil {
		return nil, err
	}
	return toListAPIKeysResponse(keys), nil
}

func (h *CoreServer) CreateOrganizationAPIKey(ctx context.Context, req *corev1.CreateAPIKeyRequestModel, params corev1.CreateOrganizationAPIKeyParams) (*corev1.CreateAPIKeyResponseModel, error) {
	key, secret, err := h.APIKeys.CreateOrganizationAPIKey(ctx, params.Login, toCreateAPIKeyInput(req))
	if err != nil {
		return nil, err
	}
	return &corev1.CreateAPIKeyResponseModel{
		APIKey: toAPIKeyModel(key),
		Secret: secret,
	}, nil
}

func (h *CoreServer) RevokeOrganizationAPIKey(ctx context.Context, params corev1.RevokeOrganizationAPIKeyParams) error {
	return h.APIKeys.RevokeOrganizationAPIKey(ctx, params.Login, params.KeyID)
}
