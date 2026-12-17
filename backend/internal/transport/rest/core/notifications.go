package core

import (
	"context"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"
)

type NotificationsReader interface {
	ListNotifications(ctx context.Context, userID uuid.UUID, filter *notificationsmodel.NotificationFilter) (*notificationsmodel.NotificationsList, error)
	GetUnreadCount(ctx context.Context, userID uuid.UUID) (int32, error)
}

func (h *CoreServer) ListNotifications(ctx context.Context, params corev1.ListNotificationsParams) (*corev1.NotificationsListResponseModel, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	page := params.Page.Or(1)
	pageSize := params.PageSize.Or(20)
	unreadOnly := params.UnreadOnly.Or(false)

	list, err := h.NotificationReads.ListNotifications(ctx, user.Id, &notificationsmodel.NotificationFilter{
		Page:       page,
		PageSize:   pageSize,
		UnreadOnly: unreadOnly,
	})
	if err != nil {
		return nil, err
	}

	return NotificationsListResponseDTO(list), nil
}

func (h *CoreServer) GetUnreadNotificationsCount(ctx context.Context) (*corev1.UnreadNotificationsCountResponseModel, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	count, err := h.NotificationReads.GetUnreadCount(ctx, user.Id)
	if err != nil {
		return nil, err
	}

	return &corev1.UnreadNotificationsCountResponseModel{Count: count}, nil
}

func (h *CoreServer) MarkNotificationAsRead(ctx context.Context, params corev1.MarkNotificationAsReadParams) error {

	err := h.Notifications.MarkAsRead(ctx, params.ID)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) MarkAllNotificationsAsRead(ctx context.Context) error {

	err := h.Notifications.MarkAllAsRead(ctx)
	if err != nil {
		return err
	}

	return nil
}
