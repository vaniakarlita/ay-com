package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
)

type mockNotificationRepo struct {
	createFunc func(ctx context.Context, userID, actorID, notifType string, threadID *string) (*repository.NotificationItem, bool, error)
	listFunc   func(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]repository.NotificationItem, error)
	readFunc   func(ctx context.Context, userID, notificationID string) error
	countFunc  func(ctx context.Context, userID string) (int32, error)
}

func (m *mockNotificationRepo) CreateNotification(ctx context.Context, userID, actorID, notifType string, threadID *string) (*repository.NotificationItem, bool, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, userID, actorID, notifType, threadID)
	}
	if userID == actorID {
		return nil, false, nil
	}
	return &repository.NotificationItem{
		ID:        "notif-1",
		UserID:    userID,
		ActorID:   actorID,
		Type:      notifType,
		ThreadID:  threadID,
		IsRead:    false,
		CreatedAt: time.Now(),
	}, true, nil
}

func (m *mockNotificationRepo) ListNotifications(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]repository.NotificationItem, error) {
	if m.listFunc != nil {
		return m.listFunc(ctx, userID, filter, limit, cursor)
	}
	return []repository.NotificationItem{}, nil
}

func (m *mockNotificationRepo) MarkAsRead(ctx context.Context, userID, notificationID string) error {
	if m.readFunc != nil {
		return m.readFunc(ctx, userID, notificationID)
	}
	return nil
}

func (m *mockNotificationRepo) GetUnreadCount(ctx context.Context, userID string) (int32, error) {
	if m.countFunc != nil {
		return m.countFunc(ctx, userID)
	}
	return 0, nil
}

func TestMockNotificationRepo_SelfAction(t *testing.T) {
	repo := &mockNotificationRepo{}
	item, created, err := repo.CreateNotification(context.Background(), "u1", "u1", "like", nil)
	assert.NoError(t, err)
	assert.False(t, created)
	assert.Nil(t, item)
}

func TestMockNotificationRepo_CreateSuccess(t *testing.T) {
	repo := &mockNotificationRepo{}
	tID := "th-1"
	item, created, err := repo.CreateNotification(context.Background(), "u1", "u2", "like", &tID)
	assert.NoError(t, err)
	assert.True(t, created)
	assert.NotNil(t, item)
	assert.Equal(t, "like", item.Type)
}
