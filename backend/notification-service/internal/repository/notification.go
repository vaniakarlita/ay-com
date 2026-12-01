package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NotificationItem struct {
	ID        string
	UserID    string
	ActorID   string
	Type      string
	ThreadID  *string
	IsRead    bool
	CreatedAt time.Time
}

type NotificationRepository interface {
	CreateNotification(ctx context.Context, userID, actorID, notifType string, threadID *string) (*NotificationItem, bool, error)
	ListNotifications(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]NotificationItem, error)
	MarkAsRead(ctx context.Context, userID, notificationID string) error
	GetUnreadCount(ctx context.Context, userID string) (int32, error)
}

type pgNotificationRepo struct {
	pool *pgxpool.Pool
}

func NewNotificationRepository(pool *pgxpool.Pool) NotificationRepository {
	return &pgNotificationRepo{pool: pool}
}

func (r *pgNotificationRepo) CreateNotification(ctx context.Context, userID, actorID, notifType string, threadID *string) (*NotificationItem, bool, error) {
	if userID == actorID {
		return nil, false, nil
	}

	query := `
		INSERT INTO notifications (user_id, actor_id, type, thread_id)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (user_id, actor_id, type, COALESCE(thread_id, '00000000-0000-0000-0000-000000000000'::uuid)) DO NOTHING
		RETURNING id::text, user_id::text, actor_id::text, type, thread_id::text, is_read, created_at
	`

	var item NotificationItem
	var tID *string
	err := r.pool.QueryRow(ctx, query, userID, actorID, notifType, threadID).Scan(
		&item.ID, &item.UserID, &item.ActorID, &item.Type, &tID, &item.IsRead, &item.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("create notification: %w", err)
	}

	item.ThreadID = tID
	return &item, true, nil
}

func (r *pgNotificationRepo) ListNotifications(ctx context.Context, userID, filter string, limit int, cursor time.Time) ([]NotificationItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	baseQuery := `
		SELECT id::text, user_id::text, actor_id::text, type, thread_id::text, is_read, created_at
		FROM notifications
		WHERE user_id = $1::uuid
	`
	args := []any{userID}

	if filter == "mentions" {
		baseQuery += ` AND type = 'mention'`
	}

	if !cursor.IsZero() {
		baseQuery += fmt.Sprintf(` AND created_at < $%d`, len(args)+1)
		args = append(args, cursor)
	}

	baseQuery += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	var items []NotificationItem
	for rows.Next() {
		var it NotificationItem
		var tID *string
		if err := rows.Scan(&it.ID, &it.UserID, &it.ActorID, &it.Type, &tID, &it.IsRead, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		it.ThreadID = tID
		items = append(items, it)
	}

	return items, nil
}

func (r *pgNotificationRepo) MarkAsRead(ctx context.Context, userID, notificationID string) error {
	if notificationID != "" {
		_, err := r.pool.Exec(ctx, `
			UPDATE notifications
			SET is_read = TRUE
			WHERE id = $1::uuid AND user_id = $2::uuid
		`, notificationID, userID)
		return err
	}

	_, err := r.pool.Exec(ctx, `
		UPDATE notifications
		SET is_read = TRUE
		WHERE user_id = $1::uuid AND is_read = FALSE
	`, userID)
	return err
}

func (r *pgNotificationRepo) GetUnreadCount(ctx context.Context, userID string) (int32, error) {
	var count int32
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM notifications
		WHERE user_id = $1::uuid AND is_read = FALSE
	`, userID).Scan(&count)
	return count, err
}
