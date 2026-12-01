package service

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/message-service/messagepb"
	"github.com/vaniakarlita/ay-com/backend/message-service/userpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockBlockChecker struct {
	blockedPairs map[string]bool
}

func (m *mockBlockChecker) CheckBlockStatus(ctx context.Context, in *userpb.CheckBlockRequest, opts ...grpc.CallOption) (*userpb.CheckBlockResponse, error) {
	if m.blockedPairs[in.UserA+":"+in.UserB] || m.blockedPairs[in.UserB+":"+in.UserA] {
		return &userpb.CheckBlockResponse{IsBlocking: true}, nil
	}
	return &userpb.CheckBlockResponse{}, nil
}

type mockMessageRepo struct {
	convs    map[string]*repository.ConversationModel
	directs  map[string]string
	messages map[string][]*repository.MessageModel
	nowFn    func() time.Time
}

func newMockMessageRepo() *mockMessageRepo {
	return &mockMessageRepo{
		convs:    make(map[string]*repository.ConversationModel),
		directs:  make(map[string]string),
		messages: make(map[string][]*repository.MessageModel),
		nowFn:    time.Now,
	}
}

func (m *mockMessageRepo) CreateOrGetDirect(ctx context.Context, userA, userB string) (*repository.ConversationModel, error) {
	key := userA + ":" + userB
	if userB < userA {
		key = userB + ":" + userA
	}
	if existingID, ok := m.directs[key]; ok {
		return m.convs[existingID], nil
	}
	id := "conv-" + key
	c := &repository.ConversationModel{
		ID:        id,
		IsGroup:   false,
		DirectKey: key,
		CreatedBy: userA,
		Participants: []repository.ParticipantModel{
			{UserID: userA, JoinedAt: m.nowFn()},
			{UserID: userB, JoinedAt: m.nowFn()},
		},
		CreatedAt: m.nowFn(),
		UpdatedAt: m.nowFn(),
	}
	m.convs[id] = c
	m.directs[key] = id
	return c, nil
}

func (m *mockMessageRepo) CreateGroup(ctx context.Context, creatorID, name string, participantIDs []string) (*repository.ConversationModel, error) {
	parts := []repository.ParticipantModel{{UserID: creatorID, JoinedAt: m.nowFn()}}
	for _, p := range participantIDs {
		parts = append(parts, repository.ParticipantModel{UserID: p, JoinedAt: m.nowFn()})
	}
	c := &repository.ConversationModel{
		ID:           "group-1",
		IsGroup:      true,
		Name:         name,
		CreatedBy:    creatorID,
		Participants: parts,
		CreatedAt:    m.nowFn(),
		UpdatedAt:    m.nowFn(),
	}
	m.convs[c.ID] = c
	return c, nil
}

func (m *mockMessageRepo) IsParticipant(ctx context.Context, convID, userID string) (bool, error) {
	c, ok := m.convs[convID]
	if !ok {
		return false, nil
	}
	for _, p := range c.Participants {
		if p.UserID == userID {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockMessageRepo) GetParticipantIDs(ctx context.Context, convID string) ([]string, error) {
	c, ok := m.convs[convID]
	if !ok {
		return nil, nil
	}
	var ids []string
	for _, p := range c.Participants {
		ids = append(ids, p.UserID)
	}
	return ids, nil
}

func (m *mockMessageRepo) GetConversation(ctx context.Context, convID, userID string) (*repository.ConversationModel, error) {
	ok, _ := m.IsParticipant(ctx, convID, userID)
	if !ok {
		return nil, repository.ErrNotParticipant
	}
	return m.convs[convID], nil
}

func (m *mockMessageRepo) ListConversations(ctx context.Context, userID, query string, filterUserIDs []string, limit, offset int) ([]*repository.ConversationModel, int64, error) {
	var out []*repository.ConversationModel
	for _, c := range m.convs {
		ok, _ := m.IsParticipant(ctx, c.ID, userID)
		if ok {
			out = append(out, c)
		}
	}
	return out, int64(len(out)), nil
}

func (m *mockMessageRepo) DeleteConversation(ctx context.Context, convID, userID string) error {
	ok, _ := m.IsParticipant(ctx, convID, userID)
	if !ok {
		return repository.ErrNotParticipant
	}
	return nil
}

func (m *mockMessageRepo) AddParticipant(ctx context.Context, convID, actorID, targetUserID string) error {
	c, ok := m.convs[convID]
	if !ok {
		return repository.ErrNotFound
	}
	if !c.IsGroup {
		return repository.ErrNotGroup
	}
	if c.CreatedBy != actorID {
		return repository.ErrForbidden
	}
	c.Participants = append(c.Participants, repository.ParticipantModel{UserID: targetUserID, JoinedAt: m.nowFn()})
	return nil
}

func (m *mockMessageRepo) RemoveParticipant(ctx context.Context, convID, actorID, targetUserID string) error {
	return nil
}

func (m *mockMessageRepo) SendMessage(ctx context.Context, msg *repository.MessageModel) (*repository.MessageModel, bool, error) {
	ok, _ := m.IsParticipant(ctx, msg.ConversationID, msg.SenderID)
	if !ok {
		return nil, false, repository.ErrNotParticipant
	}
	for _, existing := range m.messages[msg.ConversationID] {
		if msg.ClientID != "" && existing.ClientID == msg.ClientID && existing.SenderID == msg.SenderID {
			return existing, true, nil
		}
	}
	saved := &repository.MessageModel{
		ID:             "msg-" + msg.ClientID + "-" + msg.SenderID,
		ConversationID: msg.ConversationID,
		SenderID:       msg.SenderID,
		Content:        msg.Content,
		MediaURL:       msg.MediaURL,
		MediaType:      msg.MediaType,
		SharedThreadID: msg.SharedThreadID,
		ClientID:       msg.ClientID,
		CreatedAt:      m.nowFn(),
	}
	m.messages[msg.ConversationID] = append(m.messages[msg.ConversationID], saved)
	return saved, false, nil
}

func (m *mockMessageRepo) UnsendMessage(ctx context.Context, messageID, userID string) (string, error) {
	for convID, msgs := range m.messages {
		for _, msg := range msgs {
			if msg.ID == messageID {
				ok, _ := m.IsParticipant(ctx, convID, userID)
				if !ok {
					return "", repository.ErrNotFound
				}
				if msg.SenderID != userID {
					return "", repository.ErrForbidden
				}
				if m.nowFn().Sub(msg.CreatedAt) > 60*time.Second {
					return "", repository.ErrUnsendExpired
				}
				msg.Content = ""
				msg.MediaURL = ""
				msg.IsUnsent = true
				return convID, nil
			}
		}
	}
	return "", repository.ErrNotFound
}

func (m *mockMessageRepo) ListMessages(ctx context.Context, convID, userID string, cursorTime *time.Time, cursorID string, afterTime *time.Time, limit int) ([]*repository.MessageModel, string, bool, error) {
	ok, _ := m.IsParticipant(ctx, convID, userID)
	if !ok {
		return nil, "", false, repository.ErrNotParticipant
	}
	msgs := m.messages[convID]
	if len(msgs) > limit {
		last := msgs[limit-1]
		return msgs[:limit], last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.ID, true, nil
	}
	return msgs, "", false, nil
}

func (m *mockMessageRepo) SearchMessages(ctx context.Context, userID, query, convID string, limit, offset int) ([]*repository.MessageModel, int64, error) {
	return nil, 0, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestMessageService_DirectDedupAndBlock(t *testing.T) {
	repo := newMockMessageRepo()
	blocks := &mockBlockChecker{blockedPairs: map[string]bool{"u1:u3": true}}
	svc := NewMessageService(repo, nil, blocks, "https://proj.supabase.co", "media", testLogger())

	res1, err := svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u1",
		TargetUserId: "u2",
	})
	require.NoError(t, err)
	res2, err := svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u2",
		TargetUserId: "u1",
	})
	require.NoError(t, err)
	require.Equal(t, res1.Conversation.Id, res2.Conversation.Id)

	_, err = svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u1",
		TargetUserId: "u3",
	})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestMessageService_AuthorizationAndMediaValidation(t *testing.T) {
	repo := newMockMessageRepo()
	svc := NewMessageService(repo, nil, &mockBlockChecker{blockedPairs: map[string]bool{}}, "https://proj.supabase.co", "media", testLogger())

	conv, err := svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u1",
		TargetUserId: "u2",
	})
	require.NoError(t, err)

	_, err = svc.ListMessages(context.Background(), &messagepb.ListMessagesRequest{
		ConversationId: conv.Conversation.Id,
		UserId:         "outsider",
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "outsider",
		Content:        "hello",
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "u1",
		MediaUrl:       "https://evil.com/x.png",
		MediaType:      "image",
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	sent1, err := svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "u1",
		Content:        "hello",
		MediaUrl:       "https://proj.supabase.co/storage/v1/object/public/media/chat/a.png",
		MediaType:      "image",
		ClientId:       "cid-1",
	})
	require.NoError(t, err)

	sent2, err := svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "u1",
		Content:        "hello",
		ClientId:       "cid-1",
	})
	require.NoError(t, err)
	require.Equal(t, sent1.Item.Id, sent2.Item.Id)
}

func TestMessageService_UnsendWindowAndSenderCheck(t *testing.T) {
	repo := newMockMessageRepo()
	now := time.Now()
	repo.nowFn = func() time.Time { return now }
	svc := NewMessageService(repo, nil, &mockBlockChecker{blockedPairs: map[string]bool{}}, "", "", testLogger())

	conv, err := svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u1",
		TargetUserId: "u2",
	})
	require.NoError(t, err)

	m1, err := svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "u1",
		Content:        "within window",
		ClientId:       "c1",
	})
	require.NoError(t, err)

	_, err = svc.UnsendMessage(context.Background(), &messagepb.UnsendMessageRequest{
		MessageId: m1.Item.Id,
		UserId:    "u2",
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	now = now.Add(30 * time.Second)
	uRes, err := svc.UnsendMessage(context.Background(), &messagepb.UnsendMessageRequest{
		MessageId: m1.Item.Id,
		UserId:    "u1",
	})
	require.NoError(t, err)
	require.True(t, uRes.Success)

	m2, err := svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
		ConversationId: conv.Conversation.Id,
		SenderId:       "u1",
		Content:        "expired message",
		ClientId:       "c2",
	})
	require.NoError(t, err)

	now = now.Add(61 * time.Second)
	_, err = svc.UnsendMessage(context.Background(), &messagepb.UnsendMessageRequest{
		MessageId: m2.Item.Id,
		UserId:    "u1",
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestMessageService_CursorPagination(t *testing.T) {
	repo := newMockMessageRepo()
	svc := NewMessageService(repo, nil, &mockBlockChecker{blockedPairs: map[string]bool{}}, "", "", testLogger())

	conv, err := svc.CreateOrGetDirectConversation(context.Background(), &messagepb.DirectConversationRequest{
		UserId:       "u1",
		TargetUserId: "u2",
	})
	require.NoError(t, err)

	for i := 0; i < 3; i++ {
		_, err := svc.SendMessage(context.Background(), &messagepb.SendMessageRequest{
			ConversationId: conv.Conversation.Id,
			SenderId:       "u1",
			Content:        "msg",
			ClientId:       string(rune('a' + i)),
		})
		require.NoError(t, err)
	}

	page, err := svc.ListMessages(context.Background(), &messagepb.ListMessagesRequest{
		ConversationId: conv.Conversation.Id,
		UserId:         "u1",
		Limit:          2,
	})
	require.NoError(t, err)
	require.True(t, page.HasMore)
	require.NotEmpty(t, page.NextCursor)
	require.Len(t, page.Messages, 2)
}
