package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/notification-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/smtpsender"
	"github.com/vaniakarlita/ay-com/backend/notification-service/userpb"
)

type Event struct {
	Type     string  `json:"type"`
	UserID   string  `json:"user_id"`
	ActorID  string  `json:"actor_id"`
	ThreadID *string `json:"thread_id,omitempty"`
}

type Consumer struct {
	repo       repository.NotificationRepository
	userClient userpb.UserServiceClient
	authClient authpb.AuthServiceClient
	rdb        *redis.Client
	sender     *smtpsender.Sender
	logger     *slog.Logger
}

func NewConsumer(
	repo repository.NotificationRepository,
	userClient userpb.UserServiceClient,
	authClient authpb.AuthServiceClient,
	rdb *redis.Client,
	sender *smtpsender.Sender,
	logger *slog.Logger,
) *Consumer {
	return &Consumer{
		repo:       repo,
		userClient: userClient,
		authClient: authClient,
		rdb:        rdb,
		sender:     sender,
		logger:     logger,
	}
}

func (c *Consumer) ProcessEvent(ctx context.Context, data []byte) error {
	var evt Event
	if err := json.Unmarshal(data, &evt); err != nil {
		c.logger.Error("unmarshal event failed", "error", err)
		return nil
	}

	if evt.UserID == "" || evt.ActorID == "" || evt.UserID == evt.ActorID {
		return nil
	}

	if c.userClient != nil {
		blk, err := c.userClient.CheckBlockStatus(ctx, &userpb.CheckBlockRequest{
			UserA: evt.UserID,
			UserB: evt.ActorID,
		})
		if err == nil && blk != nil && (blk.IsBlocking || blk.IsBlockedBy) {
			c.logger.Debug("notification suppressed due to block", "user_id", evt.UserID, "actor_id", evt.ActorID)
			return nil
		}

		settings, err := c.userClient.GetNotificationSettings(ctx, &userpb.GetNotificationSettingsRequest{
			UserId: evt.UserID,
		})
		if err == nil && settings != nil {
			allowed := true
			switch evt.Type {
			case "like":
				allowed = settings.NotifLike
			case "repost":
				allowed = settings.NotifRepost
			case "follow":
				allowed = settings.NotifFollow
			case "mention":
				allowed = settings.NotifMention
			}
			if !allowed {
				c.logger.Debug("notification suppressed by user settings", "type", evt.Type, "user_id", evt.UserID)
				return nil
			}
		}
	}

	item, created, err := c.repo.CreateNotification(ctx, evt.UserID, evt.ActorID, evt.Type, evt.ThreadID)
	if err != nil {
		c.logger.Error("create notification failed", "error", err)
		return err
	}
	if !created || item == nil {
		return nil
	}

	if c.rdb != nil {
		count, _ := c.repo.GetUnreadCount(ctx, evt.UserID)
		payload, _ := json.Marshal(map[string]any{
			"type":         "notification",
			"notification": item,
			"unread_count": count,
		})
		_ = c.rdb.Publish(ctx, fmt.Sprintf("notif:%s", evt.UserID), payload).Err()
	}

	if c.sender != nil && c.authClient != nil {
		go func() {
			recipient, err := c.authClient.GetProfile(context.Background(), &authpb.GetProfileRequest{UserId: evt.UserID})
			if err != nil || recipient == nil {
				return
			}
			actor, err := c.authClient.GetProfile(context.Background(), &authpb.GetProfileRequest{UserId: evt.ActorID})
			actorName := "Someone"
			if err == nil && actor != nil && actor.Name != "" {
				actorName = actor.Name
			}

			adminUsers, err := c.authClient.AdminListUsers(context.Background(), &authpb.AdminListUsersRequest{
				Query: evt.UserID,
				Limit: 1,
			})
			var recipientEmail string
			if err == nil && adminUsers != nil && len(adminUsers.Users) > 0 {
				for _, u := range adminUsers.Users {
					if u.UserId == evt.UserID {
						recipientEmail = u.Email
						break
					}
				}
			}

			if recipientEmail != "" {
				subject := fmt.Sprintf("New notification from %s on AY.com", actorName)
				body := fmt.Sprintf("Hello %s,\r\n\r\n%s interacted with you (%s).\r\nCheck it out on AY.com!\r\n\r\nAY.com Team", recipient.Name, actorName, evt.Type)
				_ = c.sender.Send(recipientEmail, subject, body)
			}
		}()
	}

	return nil
}

func (c *Consumer) StartListening(ctx context.Context, ch *amqp.Channel) error {
	deliveries, err := ch.Consume("notifications", "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume notifications: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("notifications channel closed")
			}
			if err := c.ProcessEvent(ctx, d.Body); err != nil {
				_ = d.Nack(false, true)
				continue
			}
			_ = d.Ack(false)
		}
	}
}
