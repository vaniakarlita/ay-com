package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/notification-service/notificationpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type NotificationService struct {
	notificationpb.UnimplementedNotificationServiceServer
	repo   repository.NotificationRepository
	logger *slog.Logger
}

func NewNotificationService(repo repository.NotificationRepository, logger *slog.Logger) *NotificationService {
	return &NotificationService{
		repo:   repo,
		logger: logger,
	}
}

func (s *NotificationService) ListNotifications(ctx context.Context, req *notificationpb.ListNotificationsRequest) (*notificationpb.ListNotificationsResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	items, err := s.repo.ListNotifications(ctx, req.UserId, req.Filter, limit, cursorTime)
	if err != nil {
		s.logger.Error("list notifications failed", "error", err, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "list notifications failed: %v", err)
	}

	protoItems := make([]*notificationpb.NotificationItem, len(items))
	var nextCursor string
	for i, it := range items {
		thID := ""
		if it.ThreadID != nil {
			thID = *it.ThreadID
		}
		protoItems[i] = &notificationpb.NotificationItem{
			Id:        it.ID,
			UserId:    it.UserID,
			ActorId:   it.ActorID,
			Type:      it.Type,
			ThreadId:  thID,
			IsRead:    it.IsRead,
			CreatedAt: it.CreatedAt.Format(time.RFC3339Nano),
		}
		if i == len(items)-1 {
			nextCursor = it.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &notificationpb.ListNotificationsResponse{
		Notifications: protoItems,
		NextCursor:    nextCursor,
		HasMore:       len(items) >= limit,
	}, nil
}

func (s *NotificationService) MarkAsRead(ctx context.Context, req *notificationpb.MarkAsReadRequest) (*notificationpb.MarkAsReadResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	if err := s.repo.MarkAsRead(ctx, req.UserId, req.NotificationId); err != nil {
		s.logger.Error("mark as read failed", "error", err, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "mark as read failed: %v", err)
	}

	unread, err := s.repo.GetUnreadCount(ctx, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get unread count failed: %v", err)
	}

	return &notificationpb.MarkAsReadResponse{
		Success:     true,
		UnreadCount: unread,
	}, nil
}

func (s *NotificationService) GetUnreadCount(ctx context.Context, req *notificationpb.GetUnreadCountRequest) (*notificationpb.GetUnreadCountResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	unread, err := s.repo.GetUnreadCount(ctx, req.UserId)
	if err != nil {
		s.logger.Error("get unread count failed", "error", err, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "get unread count failed: %v", err)
	}

	return &notificationpb.GetUnreadCountResponse{
		UnreadCount: unread,
	}, nil
}
