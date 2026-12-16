package notifications

import (
	"context"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

type NotificationsRepo interface {
	MarkAsRead(ctx context.Context, id, userID uuid.UUID) error
	MarkAllAsRead(ctx context.Context, userID uuid.UUID) error
}

type UsersRepo interface {
	GetUserById(ctx context.Context, id uuid.UUID) (accessmodel.User, error)
}
