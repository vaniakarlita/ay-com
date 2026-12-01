package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/messagepb"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MessageHandler struct {
	msg           messagepb.MessageServiceClient
	auth          authpb.AuthServiceClient
	thread        threadpb.ThreadServiceClient
	threadHandler *ThreadHandler
	rdb           *redis.Client
	allowedOrigin string
	log           *slog.Logger
}

func NewMessageHandler(
	msg messagepb.MessageServiceClient,
	auth authpb.AuthServiceClient,
	thread threadpb.ThreadServiceClient,
	threadHandler *ThreadHandler,
	rdb *redis.Client,
	allowedOrigin string,
	log *slog.Logger,
) *MessageHandler {
	return &MessageHandler{
		msg:           msg,
		auth:          auth,
		thread:        thread,
		threadHandler: threadHandler,
		rdb:           rdb,
		allowedOrigin: strings.TrimRight(allowedOrigin, "/"),
		log:           log,
	}
}

func (h *MessageHandler) Routes(mux *http.ServeMux, authMiddleware func(http.Handler) http.Handler) {
	mux.Handle("POST /api/messages/ws-ticket", authMiddleware(http.HandlerFunc(h.createWSTicket)))
	mux.HandleFunc("GET /api/messages/ws", h.wsStream)

	mux.Handle("GET /api/messages/conversations", authMiddleware(http.HandlerFunc(h.listConversations)))
	mux.Handle("POST /api/messages/conversations/direct", authMiddleware(http.HandlerFunc(h.createOrGetDirect)))
	mux.Handle("POST /api/messages/conversations/group", authMiddleware(http.HandlerFunc(h.createGroup)))
	mux.Handle("GET /api/messages/conversations/{id}", authMiddleware(http.HandlerFunc(h.getConversation)))
	mux.Handle("DELETE /api/messages/conversations/{id}", authMiddleware(http.HandlerFunc(h.deleteConversation)))
	mux.Handle("POST /api/messages/conversations/{id}/participants", authMiddleware(http.HandlerFunc(h.addParticipant)))
	mux.Handle("DELETE /api/messages/conversations/{id}/participants/{userId}", authMiddleware(http.HandlerFunc(h.removeParticipant)))
	mux.Handle("GET /api/messages/conversations/{id}/messages", authMiddleware(http.HandlerFunc(h.listMessages)))
	mux.Handle("POST /api/messages/conversations/{id}/messages", authMiddleware(http.HandlerFunc(h.sendMessage)))
	mux.Handle("DELETE /api/messages/{messageId}", authMiddleware(http.HandlerFunc(h.unsendMessage)))
	mux.Handle("GET /api/messages/search", authMiddleware(http.HandlerFunc(h.searchMessages)))
}

func writeGRPCError(w http.ResponseWriter, err error, fallback string) {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.InvalidArgument:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
			return
		case codes.PermissionDenied:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": st.Message()})
			return
		case codes.NotFound:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": st.Message()})
			return
		case codes.FailedPrecondition:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
			return
		}
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fallback})
}

func (h *MessageHandler) createWSTicket(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if h.rdb == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "realtime service unavailable"})
		return
	}

	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create ticket"})
		return
	}
	ticket := hex.EncodeToString(b)
	if err := h.rdb.Set(r.Context(), "ws_ticket:"+ticket, userID, 30*time.Second).Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save ticket"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}

func (h *MessageHandler) wsStream(w http.ResponseWriter, r *http.Request) {
	if h.rdb == nil {
		http.Error(w, "realtime unavailable", http.StatusServiceUnavailable)
		return
	}

	ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
	if ticket == "" {
		http.Error(w, "missing ticket", http.StatusUnauthorized)
		return
	}

	userID, err := h.rdb.GetDel(r.Context(), "ws_ticket:"+ticket).Result()
	if err != nil || userID == "" {
		http.Error(w, "invalid or expired ticket", http.StatusUnauthorized)
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(req *http.Request) bool {
			origin := strings.TrimRight(req.Header.Get("Origin"), "/")
			if origin == "" {
				return false
			}
			if h.allowedOrigin != "" && origin == h.allowedOrigin {
				return true
			}
			return strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:")
		},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.log.Error("websocket upgrade failed", "error", err)
		return
	}
	defer conn.Close()

	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		defer cancel()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	pubsub := h.rdb.Subscribe(ctx, "user_chat:"+userID)
	defer pubsub.Close()
	ch := pubsub.Channel()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload)); err != nil {
				return
			}
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(10*time.Second)); err != nil {
				return
			}
		}
	}
}

type participantView struct {
	UserID            string `json:"userId"`
	Name              string `json:"name"`
	Username          string `json:"username"`
	ProfilePictureUrl string `json:"profilePictureUrl"`
	IsVerified        bool   `json:"isVerified"`
	JoinedAt          string `json:"joinedAt"`
}

func (h *MessageHandler) enrichProfiles(ctx context.Context, userIDs []string) map[string]*authpb.GetProfileResponse {
	resMap := make(map[string]*authpb.GetProfileResponse)
	if len(userIDs) == 0 {
		return resMap
	}
	uniqueMap := make(map[string]bool)
	var unique []string
	for _, id := range userIDs {
		if id != "" && !uniqueMap[id] {
			uniqueMap[id] = true
			unique = append(unique, id)
		}
	}
	pRes, err := h.auth.GetProfilesByIDs(ctx, &authpb.GetProfilesByIDsRequest{UserIds: unique})
	if err == nil && pRes != nil {
		for _, p := range pRes.Profiles {
			resMap[p.UserId] = p
		}
	}
	return resMap
}

func (h *MessageHandler) toConversationView(c *messagepb.Conversation, profiles map[string]*authpb.GetProfileResponse) map[string]any {
	parts := make([]participantView, 0, len(c.Participants))
	for _, p := range c.Participants {
		pv := participantView{
			UserID:   p.UserId,
			Name:     "Unavailable User",
			Username: "unavailable",
			JoinedAt: p.JoinedAt,
		}
		if prof, ok := profiles[p.UserId]; ok {
			pv.Name = prof.Name
			pv.Username = prof.Username
			pv.ProfilePictureUrl = prof.ProfilePictureUrl
			pv.IsVerified = prof.IsVerified
		}
		parts = append(parts, pv)
	}

	var lastMsg any
	if c.LastMessage != nil {
		lastMsg = map[string]any{
			"id":             c.LastMessage.Id,
			"conversationId": c.LastMessage.ConversationId,
			"senderId":       c.LastMessage.SenderId,
			"content":        c.LastMessage.Content,
			"mediaUrl":       c.LastMessage.MediaUrl,
			"mediaType":      c.LastMessage.MediaType,
			"sharedThreadId": c.LastMessage.SharedThreadId,
			"isUnsent":       c.LastMessage.IsUnsent,
			"clientId":       c.LastMessage.ClientId,
			"createdAt":      c.LastMessage.CreatedAt,
		}
	}

	return map[string]any{
		"id":           c.Id,
		"isGroup":      c.IsGroup,
		"name":         c.Name,
		"createdBy":    c.CreatedBy,
		"participants": parts,
		"lastMessage":  lastMsg,
		"createdAt":    c.CreatedAt,
		"updatedAt":    c.UpdatedAt,
	}
}

func (h *MessageHandler) listConversations(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	var filterUserIDs []string
	if q != "" {
		sRes, err := h.auth.SearchProfiles(r.Context(), &authpb.SearchProfilesRequest{
			Query: q,
			Limit: 50,
		})
		if err == nil && sRes != nil {
			for _, p := range sRes.Profiles {
				if p.UserId != userID {
					filterUserIDs = append(filterUserIDs, p.UserId)
				}
			}
		}
	}

	res, err := h.msg.ListConversations(r.Context(), &messagepb.ListConversationsRequest{
		UserId:        userID,
		Query:         q,
		FilterUserIds: filterUserIDs,
		Limit:         int32(limit),
		Offset:        int32(offset),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to list conversations")
		return
	}

	var allUserIDs []string
	for _, c := range res.Conversations {
		for _, p := range c.Participants {
			allUserIDs = append(allUserIDs, p.UserId)
		}
	}
	profiles := h.enrichProfiles(r.Context(), allUserIDs)

	views := make([]map[string]any, 0, len(res.Conversations))
	for _, c := range res.Conversations {
		views = append(views, h.toConversationView(c, profiles))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"conversations": views,
		"total":         res.Total,
	})
}

func (h *MessageHandler) createOrGetDirect(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	var body struct {
		TargetUserID string `json:"targetUserId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.msg.CreateOrGetDirectConversation(r.Context(), &messagepb.DirectConversationRequest{
		UserId:       userID,
		TargetUserId: strings.TrimSpace(body.TargetUserID),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to start direct conversation")
		return
	}

	var uids []string
	for _, p := range res.Conversation.Participants {
		uids = append(uids, p.UserId)
	}
	profiles := h.enrichProfiles(r.Context(), uids)

	writeJSON(w, http.StatusOK, map[string]any{
		"conversation": h.toConversationView(res.Conversation, profiles),
	})
}

func (h *MessageHandler) createGroup(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	var body struct {
		Name           string   `json:"name"`
		ParticipantIDs []string `json:"participantIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.msg.CreateGroupConversation(r.Context(), &messagepb.CreateGroupRequest{
		CreatorId:      userID,
		Name:           strings.TrimSpace(body.Name),
		ParticipantIds: body.ParticipantIDs,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to create group conversation")
		return
	}

	var uids []string
	for _, p := range res.Conversation.Participants {
		uids = append(uids, p.UserId)
	}
	profiles := h.enrichProfiles(r.Context(), uids)

	writeJSON(w, http.StatusCreated, map[string]any{
		"conversation": h.toConversationView(res.Conversation, profiles),
	})
}

func (h *MessageHandler) getConversation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	res, err := h.msg.GetConversation(r.Context(), &messagepb.GetConversationRequest{
		ConversationId: convID,
		UserId:         userID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to get conversation")
		return
	}

	var uids []string
	for _, p := range res.Conversation.Participants {
		uids = append(uids, p.UserId)
	}
	profiles := h.enrichProfiles(r.Context(), uids)

	writeJSON(w, http.StatusOK, map[string]any{
		"conversation": h.toConversationView(res.Conversation, profiles),
	})
}

func (h *MessageHandler) deleteConversation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	res, err := h.msg.DeleteConversation(r.Context(), &messagepb.ConversationActionRequest{
		ConversationId: convID,
		UserId:         userID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to delete conversation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "message": res.Message})
}

func (h *MessageHandler) addParticipant(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	var body struct {
		UserID string `json:"userId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	res, err := h.msg.AddParticipant(r.Context(), &messagepb.ParticipantActionRequest{
		ConversationId: convID,
		ActorId:        userID,
		TargetUserId:   strings.TrimSpace(body.UserID),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to add participant")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "message": res.Message})
}

func (h *MessageHandler) removeParticipant(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	targetID := r.PathValue("userId")
	res, err := h.msg.RemoveParticipant(r.Context(), &messagepb.ParticipantActionRequest{
		ConversationId: convID,
		ActorId:        userID,
		TargetUserId:   targetID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to remove participant")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "message": res.Message})
}

func (h *MessageHandler) resolveSharedThread(ctx context.Context, viewerID, threadID string) map[string]any {
	if threadID == "" {
		return nil
	}
	tRes, err := h.thread.GetThread(ctx, &threadpb.GetThreadRequest{
		ThreadId:     threadID,
		ViewerUserId: viewerID,
	})
	if err != nil || tRes == nil || tRes.Thread == nil {
		return map[string]any{
			"available": false,
			"reason":    "Thread tidak tersedia",
		}
	}
	if h.threadHandler != nil {
		vis, vErr := h.threadHandler.CheckContentVisibility(ctx, viewerID, tRes.Thread.UserId)
		if vErr != nil || !vis.Allowed {
			return map[string]any{
				"available": false,
				"reason":    "Thread tidak tersedia",
			}
		}
	}
	return map[string]any{
		"available":      true,
		"id":             tRes.Thread.Id,
		"authorName":     tRes.Thread.AuthorName,
		"authorUsername": tRes.Thread.AuthorUsername,
		"content":        tRes.Thread.Content,
		"createdAt":      tRes.Thread.CreatedAt,
	}
}

func (h *MessageHandler) toMessageViews(ctx context.Context, viewerID string, items []*messagepb.MessageItem) []map[string]any {
	views := make([]map[string]any, 0, len(items))
	threadCache := make(map[string]map[string]any)
	for _, m := range items {
		item := map[string]any{
			"id":             m.Id,
			"conversationId": m.ConversationId,
			"senderId":       m.SenderId,
			"content":        m.Content,
			"mediaUrl":       m.MediaUrl,
			"mediaType":      m.MediaType,
			"sharedThreadId": m.SharedThreadId,
			"isUnsent":       m.IsUnsent,
			"clientId":       m.ClientId,
			"createdAt":      m.CreatedAt,
		}
		if m.SharedThreadId != "" && !m.IsUnsent {
			st, ok := threadCache[m.SharedThreadId]
			if !ok {
				st = h.resolveSharedThread(ctx, viewerID, m.SharedThreadId)
				threadCache[m.SharedThreadId] = st
			}
			item["sharedThread"] = st
		}
		views = append(views, item)
	}
	return views
}

func (h *MessageHandler) listMessages(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	cursor := r.URL.Query().Get("cursor")
	after := r.URL.Query().Get("after")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 30
	}

	res, err := h.msg.ListMessages(r.Context(), &messagepb.ListMessagesRequest{
		ConversationId: convID,
		UserId:         userID,
		Cursor:         cursor,
		After:          after,
		Limit:          int32(limit),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to list messages")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"messages":   h.toMessageViews(r.Context(), userID, res.Messages),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *MessageHandler) sendMessage(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	convID := r.PathValue("id")
	var body struct {
		Content        string `json:"content"`
		MediaURL       string `json:"mediaUrl"`
		MediaType      string `json:"mediaType"`
		SharedThreadID string `json:"sharedThreadId"`
		ClientID       string `json:"clientId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.msg.SendMessage(r.Context(), &messagepb.SendMessageRequest{
		ConversationId: convID,
		SenderId:       userID,
		Content:        body.Content,
		MediaUrl:       body.MediaURL,
		MediaType:      body.MediaType,
		SharedThreadId: body.SharedThreadID,
		ClientId:       body.ClientID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to send message")
		return
	}

	views := h.toMessageViews(r.Context(), userID, []*messagepb.MessageItem{res.Item})
	writeJSON(w, http.StatusCreated, map[string]any{
		"message": views[0],
	})
}

func (h *MessageHandler) unsendMessage(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	messageID := r.PathValue("messageId")
	res, err := h.msg.UnsendMessage(r.Context(), &messagepb.UnsendMessageRequest{
		MessageId: messageID,
		UserId:    userID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to unsend message")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "message": res.Message})
}

func (h *MessageHandler) searchMessages(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	convID := strings.TrimSpace(r.URL.Query().Get("conversationId"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	res, err := h.msg.SearchMessages(r.Context(), &messagepb.SearchMessagesRequest{
		UserId:         userID,
		Query:          q,
		ConversationId: convID,
		Limit:          int32(limit),
		Offset:         int32(offset),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to search messages")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"messages": h.toMessageViews(r.Context(), userID, res.Messages),
		"total":    res.Total,
	})
}
