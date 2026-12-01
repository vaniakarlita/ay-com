package consumer_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/consumer"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/notification-service/userpb"
	"google.golang.org/grpc"
)

type mockRepo struct {
	createdCount int
	lastEvent    *repository.NotificationItem
}

func (m *mockRepo) CreateNotification(ctx context.Context, userID, actorID, notifType string, threadID *string) (*repository.NotificationItem, bool, error) {
	if userID == actorID {
		return nil, false, nil
	}
	m.createdCount++
	item := &repository.NotificationItem{
		ID:        "n1",
		UserID:    userID,
		ActorID:   actorID,
		Type:      notifType,
		ThreadID:  threadID,
		IsRead:    false,
		CreatedAt: time.Now(),
	}
	m.lastEvent = item
	return item, true, nil
}

func (m *mockRepo) ListNotifications(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]repository.NotificationItem, error) {
	return nil, nil
}

func (m *mockRepo) MarkAsRead(ctx context.Context, userID, notificationID string) error {
	return nil
}

func (m *mockRepo) GetUnreadCount(ctx context.Context, userID string) (int32, error) {
	return 1, nil
}

type mockUserClient struct {
	userpb.UserServiceClient
	blocking bool
	notifOn  bool
}

func (m *mockUserClient) CheckBlockStatus(ctx context.Context, req *userpb.CheckBlockRequest, opts ...grpc.CallOption) (*userpb.CheckBlockResponse, error) {
	return &userpb.CheckBlockResponse{
		IsBlocking:  m.blocking,
		IsBlockedBy: false,
	}, nil
}

func (m *mockUserClient) GetNotificationSettings(ctx context.Context, req *userpb.GetNotificationSettingsRequest, opts ...grpc.CallOption) (*userpb.NotificationSettingsResponse, error) {
	return &userpb.NotificationSettingsResponse{
		NotifLike:    m.notifOn,
		NotifRepost:  m.notifOn,
		NotifFollow:  m.notifOn,
		NotifMention: m.notifOn,
	}, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestProcessEvent_SelfActionIgnored(t *testing.T) {
	repo := &mockRepo{}
	c := consumer.NewConsumer(repo, nil, nil, nil, nil, testLogger())

	data, _ := json.Marshal(consumer.Event{
		Type:    "like",
		UserID:  "user-1",
		ActorID: "user-1",
	})
	err := c.ProcessEvent(context.Background(), data)
	assert.NoError(t, err)
	assert.Equal(t, 0, repo.createdCount)
}

func TestProcessEvent_BlockSuppressed(t *testing.T) {
	repo := &mockRepo{}
	userClient := &mockUserClient{blocking: true, notifOn: true}
	c := consumer.NewConsumer(repo, userClient, nil, nil, nil, testLogger())

	data, _ := json.Marshal(consumer.Event{
		Type:    "like",
		UserID:  "user-1",
		ActorID: "user-2",
	})
	err := c.ProcessEvent(context.Background(), data)
	assert.NoError(t, err)
	assert.Equal(t, 0, repo.createdCount)
}

func TestProcessEvent_SettingsSuppressed(t *testing.T) {
	repo := &mockRepo{}
	userClient := &mockUserClient{blocking: false, notifOn: false}
	c := consumer.NewConsumer(repo, userClient, nil, nil, nil, testLogger())

	data, _ := json.Marshal(consumer.Event{
		Type:    "like",
		UserID:  "user-1",
		ActorID: "user-2",
	})
	err := c.ProcessEvent(context.Background(), data)
	assert.NoError(t, err)
	assert.Equal(t, 0, repo.createdCount)
}

func TestProcessEvent_Success(t *testing.T) {
	repo := &mockRepo{}
	userClient := &mockUserClient{blocking: false, notifOn: true}
	c := consumer.NewConsumer(repo, userClient, nil, nil, nil, testLogger())

	thID := "th-1"
	data, _ := json.Marshal(consumer.Event{
		Type:     "like",
		UserID:   "user-1",
		ActorID:  "user-2",
		ThreadID: &thID,
	})
	err := c.ProcessEvent(context.Background(), data)
	assert.NoError(t, err)
	assert.Equal(t, 1, repo.createdCount)
	assert.Equal(t, "like", repo.lastEvent.Type)
}
