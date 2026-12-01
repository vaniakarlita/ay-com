package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/service"
	"github.com/vaniakarlita/ay-com/backend/notification-service/notificationpb"
)

type mockRepo struct {
	items []repository.NotificationItem
}

func (m *mockRepo) CreateNotification(ctx context.Context, userID, actorID, notifType string, threadID *string) (*repository.NotificationItem, bool, error) {
	return nil, false, nil
}

func (m *mockRepo) ListNotifications(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]repository.NotificationItem, error) {
	return m.items, nil
}

func (m *mockRepo) MarkAsRead(ctx context.Context, userID, notificationID string) error {
	return nil
}

func (m *mockRepo) GetUnreadCount(ctx context.Context, userID string) (int32, error) {
	return 2, nil
}

func TestListNotifications(t *testing.T) {
	thID := "th-1"
	repo := &mockRepo{
		items: []repository.NotificationItem{
			{
				ID:        "n1",
				UserID:    "u1",
				ActorID:   "u2",
				Type:      "like",
				ThreadID:  &thID,
				IsRead:    false,
				CreatedAt: time.Now(),
			},
		},
	}
	svc := service.NewNotificationService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := svc.ListNotifications(context.Background(), &notificationpb.ListNotificationsRequest{
		UserId: "u1",
		Limit:  10,
	})
	assert.NoError(t, err)
	assert.Len(t, res.Notifications, 1)
	assert.Equal(t, "n1", res.Notifications[0].Id)
	assert.Equal(t, "like", res.Notifications[0].Type)
}

func TestGetUnreadCount(t *testing.T) {
	repo := &mockRepo{}
	svc := service.NewNotificationService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := svc.GetUnreadCount(context.Background(), &notificationpb.GetUnreadCountRequest{
		UserId: "u1",
	})
	assert.NoError(t, err)
	assert.Equal(t, int32(2), res.UnreadCount)
}

func TestMarkAsRead(t *testing.T) {
	repo := &mockRepo{}
	svc := service.NewNotificationService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))

	res, err := svc.MarkAsRead(context.Background(), &notificationpb.MarkAsReadRequest{
		UserId: "u1",
	})
	assert.NoError(t, err)
	assert.True(t, res.Success)
	assert.Equal(t, int32(2), res.UnreadCount)
}
