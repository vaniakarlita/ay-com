package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/notificationpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/userpb"
)

type NotificationHandler struct {
	notif  notificationpb.NotificationServiceClient
	auth   authpb.AuthServiceClient
	user   userpb.UserServiceClient
	thread threadpb.ThreadServiceClient
	rdb    *redis.Client
	log    *slog.Logger
}

func NewNotificationHandler(
	notif notificationpb.NotificationServiceClient,
	auth authpb.AuthServiceClient,
	user userpb.UserServiceClient,
	thread threadpb.ThreadServiceClient,
	rdb *redis.Client,
	log *slog.Logger,
) *NotificationHandler {
	return &NotificationHandler{
		notif:  notif,
		auth:   auth,
		user:   user,
		thread: thread,
		rdb:    rdb,
		log:    log,
	}
}

func (h *NotificationHandler) Routes(mux *http.ServeMux, authMiddleware func(http.Handler) http.Handler) {
	mux.Handle("GET /api/notifications", authMiddleware(http.HandlerFunc(h.listNotifications)))
	mux.Handle("POST /api/notifications/read", authMiddleware(http.HandlerFunc(h.markAsRead)))
	mux.Handle("GET /api/notifications/unread-count", authMiddleware(http.HandlerFunc(h.getUnreadCount)))
	mux.Handle("POST /api/notifications/stream-ticket", authMiddleware(http.HandlerFunc(h.createStreamTicket)))
	mux.HandleFunc("GET /api/notifications/stream", h.streamSSE)
}

func (h *NotificationHandler) listNotifications(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	filter := r.URL.Query().Get("filter")
	if filter != "mentions" {
		filter = "all"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	cursor := r.URL.Query().Get("cursor")

	res, err := h.notif.ListNotifications(r.Context(), &notificationpb.ListNotificationsRequest{
		UserId: userID,
		Filter: filter,
		Limit:  int32(limit),
		Cursor: cursor,
	})
	if err != nil {
		h.log.Error("list notifications failed", "error", err, "user_id", userID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list notifications"})
		return
	}

	actorIDsMap := make(map[string]bool)
	for _, n := range res.Notifications {
		if n.ActorId != "" {
			actorIDsMap[n.ActorId] = true
		}
	}
	actorIDs := make([]string, 0, len(actorIDsMap))
	for id := range actorIDsMap {
		actorIDs = append(actorIDs, id)
	}

	actorProfiles := make(map[string]map[string]any)
	if len(actorIDs) > 0 {
		pRes, err := h.auth.GetProfilesByIDs(r.Context(), &authpb.GetProfilesByIDsRequest{UserIds: actorIDs})
		if err == nil && pRes != nil {
			for _, p := range pRes.Profiles {
				actorProfiles[p.UserId] = map[string]any{
					"userId":            p.UserId,
					"name":              p.Name,
					"username":          p.Username,
					"profilePictureUrl": p.ProfilePictureUrl,
					"isVerified":        p.IsVerified,
				}
			}
		}
	}

	type ViewNotif struct {
		ID        string         `json:"id"`
		Type      string         `json:"type"`
		ThreadID  string         `json:"threadId,omitempty"`
		IsRead    bool           `json:"isRead"`
		CreatedAt string         `json:"createdAt"`
		Actor     map[string]any `json:"actor"`
	}

	viewItems := make([]ViewNotif, 0, len(res.Notifications))
	for _, n := range res.Notifications {
		actorData := actorProfiles[n.ActorId]
		if actorData == nil {
			actorData = map[string]any{
				"userId":   n.ActorId,
				"name":     "User",
				"username": "user",
			}
		}
		viewItems = append(viewItems, ViewNotif{
			ID:        n.Id,
			Type:      n.Type,
			ThreadID:  n.ThreadId,
			IsRead:    n.IsRead,
			CreatedAt: n.CreatedAt,
			Actor:     actorData,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": viewItems,
		"nextCursor":    res.NextCursor,
		"hasMore":       res.HasMore,
	})
}

func (h *NotificationHandler) markAsRead(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var reqBody struct {
		NotificationID string `json:"notificationId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&reqBody)

	res, err := h.notif.MarkAsRead(r.Context(), &notificationpb.MarkAsReadRequest{
		UserId:         userID,
		NotificationId: reqBody.NotificationID,
	})
	if err != nil {
		h.log.Error("mark as read failed", "error", err, "user_id", userID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to mark as read"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success":     res.Success,
		"unreadCount": res.UnreadCount,
	})
}

func (h *NotificationHandler) getUnreadCount(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	res, err := h.notif.GetUnreadCount(r.Context(), &notificationpb.GetUnreadCountRequest{
		UserId: userID,
	})
	if err != nil {
		h.log.Error("get unread count failed", "error", err, "user_id", userID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to get unread count"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"unreadCount": res.UnreadCount,
	})
}

func (h *NotificationHandler) createStreamTicket(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	ticket := hex.EncodeToString(b)

	if h.rdb != nil {
		_ = h.rdb.Set(r.Context(), fmt.Sprintf("stream_ticket:%s", ticket), userID, 30*time.Second).Err()
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"ticket": ticket,
	})
}

func (h *NotificationHandler) streamSSE(w http.ResponseWriter, r *http.Request) {
	ticket := r.URL.Query().Get("ticket")
	if ticket == "" {
		http.Error(w, "missing ticket", http.StatusUnauthorized)
		return
	}

	if h.rdb == nil {
		http.Error(w, "stream unavailable", http.StatusServiceUnavailable)
		return
	}

	ticketKey := fmt.Sprintf("stream_ticket:%s", ticket)
	userID, err := h.rdb.Get(r.Context(), ticketKey).Result()
	if err != nil || userID == "" {
		http.Error(w, "invalid or expired ticket", http.StatusUnauthorized)
		return
	}
	_ = h.rdb.Del(r.Context(), ticketKey).Err()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	_, _ = fmt.Fprintf(w, "event: connected\ndata: {}\n\n")
	flusher.Flush()

	pubsub := h.rdb.Subscribe(r.Context(), fmt.Sprintf("notif:%s", userID))
	defer pubsub.Close()

	ch := pubsub.Channel()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, ": keepalive\n\n")
			flusher.Flush()
		case msg, ok := <-ch:
			if !ok {
				return
			}
			_, _ = fmt.Fprintf(w, "event: notification\ndata: %s\n\n", msg.Payload)
			flusher.Flush()
		}
	}
}
