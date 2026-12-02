package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/message-service/messagepb"
	"github.com/vaniakarlita/ay-com/backend/message-service/userpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxMessageLen = 2000

type BlockChecker interface {
	CheckBlockStatus(ctx context.Context, in *userpb.CheckBlockRequest, opts ...grpc.CallOption) (*userpb.CheckBlockResponse, error)
}

type MessageService struct {
	messagepb.UnimplementedMessageServiceServer
	repo           repository.MessageRepository
	rdb            *redis.Client
	blockChecker   BlockChecker
	supabasePrefix string
	log            *slog.Logger
}

func NewMessageService(repo repository.MessageRepository, rdb *redis.Client, blockChecker BlockChecker, supabaseURL, supabaseBucket string, log *slog.Logger) *MessageService {
	prefix := ""
	if strings.TrimSpace(supabaseURL) != "" && strings.TrimSpace(supabaseBucket) != "" {
		prefix = strings.TrimRight(supabaseURL, "/") + "/storage/v1/object/public/" + strings.Trim(supabaseBucket, "/") + "/"
	}
	return &MessageService{
		repo:           repo,
		rdb:            rdb,
		blockChecker:   blockChecker,
		supabasePrefix: prefix,
		log:            log,
	}
}

func (s *MessageService) isBlocked(ctx context.Context, userA, userB string) (bool, error) {
	if s.blockChecker == nil || userA == "" || userB == "" || userA == userB {
		return false, nil
	}
	res, err := s.blockChecker.CheckBlockStatus(ctx, &userpb.CheckBlockRequest{
		UserA: userA,
		UserB: userB,
	})
	if err != nil {
		return false, err
	}
	return res.IsBlocking || res.IsBlockedBy, nil
}

func (s *MessageService) validateMediaURL(raw string) error {
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "/api/uploads/files/") ||
		((strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")) && strings.Contains(raw, "/api/uploads/files/")) {
		return nil
	}
	if s.supabasePrefix != "" {
		if !strings.HasPrefix(raw, s.supabasePrefix) {
			return errors.New("media_url must belong to the application storage bucket")
		}
		return nil
	}
	if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
		return errors.New("invalid media_url")
	}
	return nil
}

func (s *MessageService) publishUserEvent(ctx context.Context, userIDs []string, payload map[string]any) {
	if s.rdb == nil || len(userIDs) == 0 {
		return
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	for _, uid := range userIDs {
		if uid == "" {
			continue
		}
		_ = s.rdb.Publish(ctx, "user_chat:"+uid, string(data)).Err()
	}
}

func toProtoMessage(m *repository.MessageModel) *messagepb.MessageItem {
	if m == nil {
		return nil
	}
	return &messagepb.MessageItem{
		Id:             m.ID,
		ConversationId: m.ConversationID,
		SenderId:       m.SenderID,
		Content:        m.Content,
		MediaUrl:       m.MediaURL,
		MediaType:      m.MediaType,
		SharedThreadId: m.SharedThreadID,
		IsUnsent:       m.IsUnsent,
		ClientId:       m.ClientID,
		CreatedAt:      m.CreatedAt.Format(time.RFC3339Nano),
	}
}

func toProtoConversation(c *repository.ConversationModel) *messagepb.Conversation {
	if c == nil {
		return nil
	}
	parts := make([]*messagepb.Participant, len(c.Participants))
	for i, p := range c.Participants {
		parts[i] = &messagepb.Participant{
			UserId:   p.UserID,
			JoinedAt: p.JoinedAt.Format(time.RFC3339),
		}
	}
	return &messagepb.Conversation{
		Id:           c.ID,
		IsGroup:      c.IsGroup,
		Name:         c.Name,
		CreatedBy:    c.CreatedBy,
		Participants: parts,
		LastMessage:  toProtoMessage(c.LastMessage),
		CreatedAt:    c.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    c.UpdatedAt.Format(time.RFC3339),
	}
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotParticipant), errors.Is(err, repository.ErrForbidden):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, repository.ErrUnsendExpired), errors.Is(err, repository.ErrGroupLimit), errors.Is(err, repository.ErrNotGroup):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func (s *MessageService) CreateOrGetDirectConversation(ctx context.Context, req *messagepb.DirectConversationRequest) (*messagepb.ConversationResponse, error) {
	if req.UserId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id and target_user_id are required")
	}
	if req.UserId == req.TargetUserId {
		return nil, status.Error(codes.InvalidArgument, "cannot create direct conversation with yourself")
	}

	blocked, err := s.isBlocked(ctx, req.UserId, req.TargetUserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to verify block status")
	}
	if blocked {
		return nil, status.Error(codes.PermissionDenied, "cannot message this user")
	}

	conv, err := s.repo.CreateOrGetDirect(ctx, req.UserId, req.TargetUserId)
	if err != nil {
		return nil, mapRepoErr(err)
	}

	return &messagepb.ConversationResponse{
		Success:      true,
		Message:      "Conversation ready",
		Conversation: toProtoConversation(conv),
	}, nil
}

func (s *MessageService) CreateGroupConversation(ctx context.Context, req *messagepb.CreateGroupRequest) (*messagepb.ConversationResponse, error) {
	name := strings.TrimSpace(req.Name)
	if req.CreatorId == "" || name == "" {
		return nil, status.Error(codes.InvalidArgument, "creator_id and group name are required")
	}
	if len(req.ParticipantIds) == 0 {
		return nil, status.Error(codes.InvalidArgument, "at least one participant is required")
	}

	for _, pid := range req.ParticipantIds {
		if pid == "" || pid == req.CreatorId {
			continue
		}
		blocked, err := s.isBlocked(ctx, req.CreatorId, pid)
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to verify block status")
		}
		if blocked {
			return nil, status.Error(codes.PermissionDenied, "cannot add blocked user to group")
		}
	}

	conv, err := s.repo.CreateGroup(ctx, req.CreatorId, name, req.ParticipantIds)
	if err != nil {
		return nil, mapRepoErr(err)
	}

	pids := make([]string, len(conv.Participants))
	for i, p := range conv.Participants {
		pids[i] = p.UserID
	}
	s.publishUserEvent(ctx, pids, map[string]any{
		"type":           "conversation_updated",
		"conversationId": conv.ID,
	})

	return &messagepb.ConversationResponse{
		Success:      true,
		Message:      "Group conversation created",
		Conversation: toProtoConversation(conv),
	}, nil
}

func (s *MessageService) GetConversation(ctx context.Context, req *messagepb.GetConversationRequest) (*messagepb.ConversationResponse, error) {
	if req.ConversationId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id and user_id are required")
	}
	conv, err := s.repo.GetConversation(ctx, req.ConversationId, req.UserId)
	if err != nil {
		return nil, mapRepoErr(err)
	}
	return &messagepb.ConversationResponse{
		Success:      true,
		Conversation: toProtoConversation(conv),
	}, nil
}

func (s *MessageService) ListConversations(ctx context.Context, req *messagepb.ListConversationsRequest) (*messagepb.ListConversationsResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	convs, total, err := s.repo.ListConversations(ctx, req.UserId, req.Query, req.FilterUserIds, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, mapRepoErr(err)
	}
	out := make([]*messagepb.Conversation, len(convs))
	for i, c := range convs {
		out[i] = toProtoConversation(c)
	}
	return &messagepb.ListConversationsResponse{
		Conversations: out,
		Total:         total,
	}, nil
}

func (s *MessageService) DeleteConversation(ctx context.Context, req *messagepb.ConversationActionRequest) (*messagepb.ActionResponse, error) {
	if req.ConversationId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id and user_id are required")
	}
	if err := s.repo.DeleteConversation(ctx, req.ConversationId, req.UserId); err != nil {
		return nil, mapRepoErr(err)
	}
	return &messagepb.ActionResponse{
		Success: true,
		Message: "Conversation deleted from your history",
	}, nil
}

func (s *MessageService) AddParticipant(ctx context.Context, req *messagepb.ParticipantActionRequest) (*messagepb.ActionResponse, error) {
	if req.ConversationId == "" || req.ActorId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id, actor_id, and target_user_id are required")
	}
	blocked, err := s.isBlocked(ctx, req.ActorId, req.TargetUserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to verify block status")
	}
	if blocked {
		return nil, status.Error(codes.PermissionDenied, "cannot add blocked user")
	}
	if err := s.repo.AddParticipant(ctx, req.ConversationId, req.ActorId, req.TargetUserId); err != nil {
		return nil, mapRepoErr(err)
	}

	pids, _ := s.repo.GetParticipantIDs(ctx, req.ConversationId)
	s.publishUserEvent(ctx, pids, map[string]any{
		"type":           "conversation_updated",
		"conversationId": req.ConversationId,
	})

	return &messagepb.ActionResponse{
		Success: true,
		Message: "Participant added",
	}, nil
}

func (s *MessageService) RemoveParticipant(ctx context.Context, req *messagepb.ParticipantActionRequest) (*messagepb.ActionResponse, error) {
	if req.ConversationId == "" || req.ActorId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id, actor_id, and target_user_id are required")
	}
	pids, _ := s.repo.GetParticipantIDs(ctx, req.ConversationId)
	if err := s.repo.RemoveParticipant(ctx, req.ConversationId, req.ActorId, req.TargetUserId); err != nil {
		return nil, mapRepoErr(err)
	}

	s.publishUserEvent(ctx, pids, map[string]any{
		"type":           "conversation_updated",
		"conversationId": req.ConversationId,
	})

	return &messagepb.ActionResponse{
		Success: true,
		Message: "Participant removed",
	}, nil
}

func (s *MessageService) SendMessage(ctx context.Context, req *messagepb.SendMessageRequest) (*messagepb.MessageResponse, error) {
	if req.ConversationId == "" || req.SenderId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id and sender_id are required")
	}

	content := strings.TrimSpace(req.Content)
	mediaURL := strings.TrimSpace(req.MediaUrl)
	mediaType := strings.TrimSpace(req.MediaType)
	sharedThreadID := strings.TrimSpace(req.SharedThreadId)

	if content == "" && mediaURL == "" && sharedThreadID == "" {
		return nil, status.Error(codes.InvalidArgument, "message must have content, media, or shared thread")
	}
	if utf8.RuneCountInString(content) > maxMessageLen {
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("message content exceeds %d characters", maxMessageLen))
	}
	if mediaType != "" && mediaType != "image" && mediaType != "gif" && mediaType != "video" {
		return nil, status.Error(codes.InvalidArgument, "invalid media_type")
	}
	if mediaURL != "" {
		if err := s.validateMediaURL(mediaURL); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if mediaType == "" {
			mediaType = "image"
		}
	}

	conv, err := s.repo.GetConversation(ctx, req.ConversationId, req.SenderId)
	if err != nil {
		return nil, mapRepoErr(err)
	}

	if !conv.IsGroup {
		for _, p := range conv.Participants {
			if p.UserID != req.SenderId {
				blocked, err := s.isBlocked(ctx, req.SenderId, p.UserID)
				if err != nil {
					return nil, status.Error(codes.Internal, "failed to verify block status")
				}
				if blocked {
					return nil, status.Error(codes.PermissionDenied, "cannot message this user")
				}
			}
		}
	}

	saved, duplicate, err := s.repo.SendMessage(ctx, &repository.MessageModel{
		ConversationID: req.ConversationId,
		SenderID:       req.SenderId,
		Content:        content,
		MediaURL:       mediaURL,
		MediaType:      mediaType,
		SharedThreadID: sharedThreadID,
		ClientID:       strings.TrimSpace(req.ClientId),
	})
	if err != nil {
		return nil, mapRepoErr(err)
	}

	if !duplicate {
		pids := make([]string, len(conv.Participants))
		for i, p := range conv.Participants {
			pids[i] = p.UserID
		}
		s.publishUserEvent(ctx, pids, map[string]any{
			"type": "message",
			"message": map[string]any{
				"id":             saved.ID,
				"conversationId": saved.ConversationID,
				"senderId":       saved.SenderID,
				"content":        saved.Content,
				"mediaUrl":       saved.MediaURL,
				"mediaType":      saved.MediaType,
				"sharedThreadId": saved.SharedThreadID,
				"isUnsent":       saved.IsUnsent,
				"clientId":       saved.ClientID,
				"createdAt":      saved.CreatedAt.Format(time.RFC3339Nano),
			},
		})
	}

	return &messagepb.MessageResponse{
		Success: true,
		Message: "Message sent",
		Item:    toProtoMessage(saved),
	}, nil
}

func (s *MessageService) UnsendMessage(ctx context.Context, req *messagepb.UnsendMessageRequest) (*messagepb.ActionResponse, error) {
	if req.MessageId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "message_id and user_id are required")
	}

	convID, err := s.repo.UnsendMessage(ctx, req.MessageId, req.UserId)
	if err != nil {
		return nil, mapRepoErr(err)
	}

	pids, _ := s.repo.GetParticipantIDs(ctx, convID)
	s.publishUserEvent(ctx, pids, map[string]any{
		"type":           "unsend",
		"conversationId": convID,
		"messageId":      req.MessageId,
	})

	return &messagepb.ActionResponse{
		Success: true,
		Message: "Message unsent",
	}, nil
}

func (s *MessageService) ListMessages(ctx context.Context, req *messagepb.ListMessagesRequest) (*messagepb.ListMessagesResponse, error) {
	if req.ConversationId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "conversation_id and user_id are required")
	}

	var cursorTime *time.Time
	var cursorID string
	if req.Cursor != "" {
		parts := strings.SplitN(req.Cursor, "|", 2)
		if len(parts) == 2 {
			if t, err := time.Parse(time.RFC3339Nano, parts[0]); err == nil {
				cursorTime = &t
				cursorID = parts[1]
			}
		}
	}

	var afterTime *time.Time
	if req.After != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.After); err == nil {
			afterTime = &t
		}
	}

	msgs, nextCursor, hasMore, err := s.repo.ListMessages(ctx, req.ConversationId, req.UserId, cursorTime, cursorID, afterTime, int(req.Limit))
	if err != nil {
		return nil, mapRepoErr(err)
	}

	out := make([]*messagepb.MessageItem, len(msgs))
	for i, m := range msgs {
		out[i] = toProtoMessage(m)
	}
	return &messagepb.ListMessagesResponse{
		Messages:   out,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *MessageService) SearchMessages(ctx context.Context, req *messagepb.SearchMessagesRequest) (*messagepb.SearchMessagesResponse, error) {
	if req.UserId == "" || strings.TrimSpace(req.Query) == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id and query are required")
	}

	msgs, total, err := s.repo.SearchMessages(ctx, req.UserId, req.Query, req.ConversationId, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, mapRepoErr(err)
	}

	out := make([]*messagepb.MessageItem, len(msgs))
	for i, m := range msgs {
		out[i] = toProtoMessage(m)
	}
	return &messagepb.SearchMessagesResponse{
		Messages: out,
		Total:    total,
	}, nil
}
