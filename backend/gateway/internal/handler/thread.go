package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/userpb"
)

type ThreadHandler struct {
	threadClient threadpb.ThreadServiceClient
	authClient   authpb.AuthServiceClient
	userClient   userpb.UserServiceClient
	log          *slog.Logger
}

func NewThreadHandler(
	threadClient threadpb.ThreadServiceClient,
	authClient authpb.AuthServiceClient,
	userClient userpb.UserServiceClient,
	log *slog.Logger,
) *ThreadHandler {
	return &ThreadHandler{
		threadClient: threadClient,
		authClient:   authClient,
		userClient:   userClient,
		log:          log,
	}
}

type mediaPayload struct {
	URL       string `json:"url"`
	MediaType string `json:"mediaType"`
}

type pollPayload struct {
	Options         []string `json:"options"`
	DurationMinutes int32    `json:"durationMinutes"`
}

type createThreadPayload struct {
	Content         string         `json:"content"`
	ReplyPermission string         `json:"replyPermission"`
	ViewPermission  string         `json:"viewPermission"`
	Categories      []string       `json:"categories"`
	CommunityID     string         `json:"communityId"`
	ScheduledAt     string         `json:"scheduledAt"`
	ParentID        string         `json:"parentId"`
	Media           []mediaPayload `json:"media"`
	Poll            *pollPayload   `json:"poll"`
}

func (h *ThreadHandler) Routes(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	mux.HandleFunc("GET /api/categories", h.GetCategories)
	mux.Handle("POST /api/threads", auth(http.HandlerFunc(h.CreateThread)))
	mux.Handle("GET /api/threads/feed", auth(http.HandlerFunc(h.ListFeed)))
	mux.Handle("GET /api/threads/{id}", auth(http.HandlerFunc(h.GetThread)))
	mux.Handle("GET /api/threads/{id}/replies", auth(http.HandlerFunc(h.ListReplies)))
	mux.Handle("DELETE /api/threads/{id}", auth(http.HandlerFunc(h.DeleteThread)))

	mux.Handle("POST /api/threads/{id}/like", auth(http.HandlerFunc(h.LikeThread)))
	mux.Handle("DELETE /api/threads/{id}/like", auth(http.HandlerFunc(h.UnlikeThread)))
	mux.Handle("POST /api/threads/{id}/repost", auth(http.HandlerFunc(h.RepostThread)))
	mux.Handle("DELETE /api/threads/{id}/repost", auth(http.HandlerFunc(h.UnrepostThread)))
	mux.Handle("POST /api/threads/{id}/bookmark", auth(http.HandlerFunc(h.BookmarkThread)))
	mux.Handle("DELETE /api/threads/{id}/bookmark", auth(http.HandlerFunc(h.UnbookmarkThread)))
	mux.Handle("GET /api/bookmarks", auth(http.HandlerFunc(h.ListBookmarks)))
	mux.Handle("GET /api/users/{id}/threads", auth(http.HandlerFunc(h.ListUserThreads)))
	mux.Handle("GET /api/users/{id}/replies", auth(http.HandlerFunc(h.ListUserReplies)))
	mux.Handle("GET /api/users/{id}/likes", auth(http.HandlerFunc(h.ListUserLikes)))
	mux.Handle("GET /api/users/{id}/media", auth(http.HandlerFunc(h.ListUserMedia)))
	mux.Handle("PUT /api/threads/{id}/pin", auth(http.HandlerFunc(h.PinThread)))
	mux.Handle("DELETE /api/threads/{id}/pin", auth(http.HandlerFunc(h.UnpinThread)))
	mux.Handle("POST /api/threads/{id}/pin", auth(http.HandlerFunc(h.TogglePin)))
	mux.Handle("POST /api/threads/{id}/poll/vote", auth(http.HandlerFunc(h.VotePoll)))
}

func (h *ThreadHandler) CreateThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
		return
	}

	var body createThreadPayload
	if !decode(w, r, &body) {
		return
	}

	if body.Content == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Content cannot be empty"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	prof, err := h.authClient.GetProfile(ctx, &authpb.GetProfileRequest{UserId: userID})
	authorName := "User"
	authorUsername := "user"
	authorAvatar := ""
	if err == nil && prof != nil {
		authorName = prof.Name
		authorUsername = prof.Username
		authorAvatar = prof.ProfilePictureUrl
	}

	var pbMedia []*threadpb.MediaInput
	for _, m := range body.Media {
		if m.URL != "" {
			pbMedia = append(pbMedia, &threadpb.MediaInput{
				Url:       m.URL,
				MediaType: m.MediaType,
			})
		}
	}

	var pbPoll *threadpb.PollInput
	if body.Poll != nil && len(body.Poll.Options) > 0 {
		pbPoll = &threadpb.PollInput{
			Options:         body.Poll.Options,
			DurationMinutes: body.Poll.DurationMinutes,
		}
	}

	res, err := h.threadClient.CreateThread(ctx, &threadpb.CreateThreadRequest{
		UserId:           userID,
		AuthorName:       authorName,
		AuthorUsername:   authorUsername,
		AuthorAvatarUrl:  authorAvatar,
		AuthorIsVerified: false,
		Content:          body.Content,
		ReplyPermission:  body.ReplyPermission,
		ViewPermission:   body.ViewPermission,
		Categories:       body.Categories,
		CommunityId:      body.CommunityID,
		ScheduledAt:      body.ScheduledAt,
		ParentId:         body.ParentID,
		Media:            pbMedia,
		Poll:             pbPoll,
	})
	if err != nil {
		h.log.Error("failed to create thread", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to create thread"})
		return
	}

	writeJSON(w, http.StatusCreated, ThreadToMap(res.Thread))
}

func (h *ThreadHandler) ListFeed(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	feedType := r.URL.Query().Get("type")
	limitStr := r.URL.Query().Get("limit")
	cursor := r.URL.Query().Get("cursor")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	if feedType == "following" {
		followRes, err := h.userClient.ListFollowingIDs(ctx, &userpb.ListFollowingIDsRequest{
			UserId: userID,
			Limit:  500,
		})
		if err != nil || len(followRes.FollowingIds) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{
				"threads":    []any{},
				"nextCursor": "",
				"hasMore":    false,
			})
			return
		}

		res, err := h.threadClient.ListFollowingFeed(ctx, &threadpb.ListFollowingFeedRequest{
			ViewerUserId:  userID,
			AuthorUserIds: followRes.FollowingIds,
			Limit:         int32(limit),
			Cursor:        cursor,
		})
		if err != nil {
			h.log.Error("failed to list following feed", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch following feed"})
			return
		}

		h.hydrateAuthors(ctx, res.Threads)

		writeJSON(w, http.StatusOK, map[string]any{
			"threads":    ThreadsToSlice(res.Threads),
			"nextCursor": res.NextCursor,
			"hasMore":    res.HasMore,
		})
		return
	}

	res, err := h.threadClient.ListFeed(ctx, &threadpb.ListFeedRequest{
		ViewerUserId: userID,
		FeedType:     "for-you",
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list feed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch feed"})
		return
	}

	var authorIDs []string
	for _, t := range res.Threads {
		authorIDs = append(authorIDs, t.UserId)
	}

	visibleMap, _ := h.FilterVisibleAuthorIDs(ctx, userID, authorIDs)

	var filteredThreads []*threadpb.Thread
	for _, t := range res.Threads {
		if t.IsAd || visibleMap[t.UserId] {
			filteredThreads = append(filteredThreads, t)
		}
	}

	h.hydrateAuthors(ctx, filteredThreads)

	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(filteredThreads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) DeleteThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.DeleteThread(ctx, &threadpb.DeleteThreadRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to delete thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Cannot delete thread"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
	})
}

func (h *ThreadHandler) GetCategories(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.GetCategories(ctx, &threadpb.GetCategoriesRequest{})
	if err != nil {
		h.log.Error("failed to get categories", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch categories"})
		return
	}

	writeJSON(w, http.StatusOK, res.Categories)
}

func (h *ThreadHandler) LikeThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.LikeThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to like thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to like thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) UnlikeThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.UnlikeThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to unlike thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to unlike thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) RepostThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.RepostThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to repost thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to repost thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) UnrepostThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.UnrepostThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to unrepost thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to unrepost thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) BookmarkThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.BookmarkThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to bookmark thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to bookmark thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) UnbookmarkThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.UnbookmarkThread(ctx, &threadpb.InteractionRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to unbookmark thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to unbookmark thread"})
		return
	}
	writeJSON(w, http.StatusOK, InteractionToMap(res))
}

func (h *ThreadHandler) ListBookmarks(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	query := r.URL.Query().Get("q")
	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.ListBookmarks(ctx, &threadpb.ListBookmarksRequest{
		UserId: userID,
		Query:  query,
		Limit:  int32(limit),
		Cursor: cursor,
	})
	if err != nil {
		h.log.Error("failed to list bookmarks", "error", err, "user_id", userID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch bookmarks"})
		return
	}

	h.hydrateAuthors(ctx, res.Threads)
	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) GetThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.GetThread(ctx, &threadpb.GetThreadRequest{
		ThreadId:     threadID,
		ViewerUserId: userID,
	})
	if err != nil {
		h.log.Error("failed to get thread", "error", err, "thread_id", threadID)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Thread not found"})
		return
	}

	decision, err := h.CheckContentVisibility(ctx, userID, res.Thread.UserId)
	if err != nil || !decision.Allowed {
		if decision.Reason == "private" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "This account is private. Follow this account to see their posts."})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Thread not found"})
		return
	}

	h.hydrateAuthors(ctx, []*threadpb.Thread{res.Thread})
	writeJSON(w, http.StatusOK, ThreadToMap(res.Thread))
}

func (h *ThreadHandler) ListReplies(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	parentID := r.PathValue("id")
	if parentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Parent Thread ID required"})
		return
	}

	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	parentThread, pErr := h.threadClient.GetThread(ctx, &threadpb.GetThreadRequest{
		ThreadId:     parentID,
		ViewerUserId: userID,
	})
	if pErr == nil && parentThread != nil && parentThread.Thread != nil {
		pDecision, _ := h.CheckContentVisibility(ctx, userID, parentThread.Thread.UserId)
		if !pDecision.Allowed {
			if pDecision.Reason == "private" {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "This account is private. Follow this account to see their replies."})
				return
			}
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Thread not found"})
			return
		}
	}

	res, err := h.threadClient.ListReplies(ctx, &threadpb.ListRepliesRequest{
		ParentId:     parentID,
		ViewerUserId: userID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list replies", "error", err, "parent_id", parentID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch replies"})
		return
	}

	var replyAuthorIDs []string
	for _, rep := range res.Replies {
		replyAuthorIDs = append(replyAuthorIDs, rep.UserId)
	}

	visibleMap, _ := h.FilterVisibleAuthorIDs(ctx, userID, replyAuthorIDs)
	var filteredReplies []*threadpb.Thread
	for _, rep := range res.Replies {
		if visibleMap[rep.UserId] {
			filteredReplies = append(filteredReplies, rep)
		}
	}

	h.hydrateAuthors(ctx, filteredReplies)
	writeJSON(w, http.StatusOK, map[string]any{
		"replies":    ThreadsToSlice(filteredReplies),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) ListUserThreads(w http.ResponseWriter, r *http.Request) {
	viewerID := middleware.UserID(r.Context())
	authorID := r.PathValue("id")
	if authorID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "User ID required"})
		return
	}

	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	decision, err := h.CheckContentVisibility(ctx, viewerID, authorID)
	if err != nil || !decision.Allowed {
		if decision.Reason == "private" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "This account is private. Follow this account to see their posts."})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "User not found"})
		return
	}

	res, err := h.threadClient.ListUserThreads(ctx, &threadpb.ListUserThreadsRequest{
		AuthorUserId: authorID,
		ViewerUserId: viewerID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list user threads", "error", err, "author_id", authorID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch user threads"})
		return
	}

	h.hydrateAuthors(ctx, res.Threads)
	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) ListUserReplies(w http.ResponseWriter, r *http.Request) {
	viewerID := middleware.UserID(r.Context())
	authorID := r.PathValue("id")
	if authorID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "User ID required"})
		return
	}

	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	decision, err := h.CheckContentVisibility(ctx, viewerID, authorID)
	if err != nil || !decision.Allowed {
		if decision.Reason == "private" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "This account is private. Follow this account to see their replies."})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "User not found"})
		return
	}

	res, err := h.threadClient.ListUserReplies(ctx, &threadpb.ListUserThreadsRequest{
		AuthorUserId: authorID,
		ViewerUserId: viewerID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list user replies", "error", err, "author_id", authorID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch user replies"})
		return
	}

	h.hydrateAuthors(ctx, res.Threads)
	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) ListUserLikes(w http.ResponseWriter, r *http.Request) {
	viewerID := middleware.UserID(r.Context())
	targetUserID := r.PathValue("id")
	if targetUserID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "User ID required"})
		return
	}

	if viewerID != targetUserID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "You are not authorized to view this user's likes"})
		return
	}

	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.ListUserLikes(ctx, &threadpb.ListUserThreadsRequest{
		AuthorUserId: targetUserID,
		ViewerUserId: viewerID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list user likes", "error", err, "user_id", targetUserID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch liked threads"})
		return
	}

	h.hydrateAuthors(ctx, res.Threads)
	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) ListUserMedia(w http.ResponseWriter, r *http.Request) {
	viewerID := middleware.UserID(r.Context())
	authorID := r.PathValue("id")
	if authorID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "User ID required"})
		return
	}

	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	decision, err := h.CheckContentVisibility(ctx, viewerID, authorID)
	if err != nil || !decision.Allowed {
		if decision.Reason == "private" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "This account is private. Follow this account to see their media."})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "User not found"})
		return
	}

	res, err := h.threadClient.ListUserMedia(ctx, &threadpb.ListUserThreadsRequest{
		AuthorUserId: authorID,
		ViewerUserId: viewerID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("failed to list user media", "error", err, "author_id", authorID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch user media"})
		return
	}

	h.hydrateAuthors(ctx, res.Threads)
	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}

func (h *ThreadHandler) TogglePin(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.TogglePin(ctx, &threadpb.TogglePinRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to toggle pin", "error", err, "thread_id", threadID, "user_id", userID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Failed to toggle pin on thread"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "isPinned": res.IsPinned, "message": res.Message})
}

func (h *ThreadHandler) PinThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.PinThread(ctx, &threadpb.PinThreadRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to pin thread", "error", err, "thread_id", threadID, "user_id", userID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Failed to pin thread"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "isPinned": res.IsPinned, "message": res.Message})
}

func (h *ThreadHandler) UnpinThread(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.UnpinThread(ctx, &threadpb.PinThreadRequest{
		ThreadId: threadID,
		UserId:   userID,
	})
	if err != nil {
		h.log.Error("failed to unpin thread", "error", err, "thread_id", threadID, "user_id", userID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Failed to unpin thread"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"success": res.Success, "isPinned": res.IsPinned, "message": res.Message})
}

func (h *ThreadHandler) VotePoll(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thread ID required"})
		return
	}

	var body struct {
		OptionID string `json:"optionId"`
	}
	if !decode(w, r, &body) || body.OptionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "optionId is required"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.VotePoll(ctx, &threadpb.VotePollRequest{
		ThreadId: threadID,
		UserId:   userID,
		OptionId: body.OptionID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to vote poll")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"poll": PollToMap(res.Poll),
	})
}

func (h *ThreadHandler) hydrateAuthors(ctx context.Context, threads []*threadpb.Thread) {
	if len(threads) == 0 || h.authClient == nil {
		return
	}
	seen := make(map[string]struct{}, len(threads))
	ids := make([]string, 0, len(threads))
	for _, t := range threads {
		if t == nil || t.UserId == "" {
			continue
		}
		if _, ok := seen[t.UserId]; !ok {
			seen[t.UserId] = struct{}{}
			ids = append(ids, t.UserId)
		}
	}
	if len(ids) == 0 {
		return
	}
	profRes, err := h.authClient.GetProfilesByIDs(ctx, &authpb.GetProfilesByIDsRequest{UserIds: ids})
	if err != nil || profRes == nil {
		return
	}
	byID := make(map[string]*authpb.GetProfileResponse, len(profRes.Profiles))
	for _, p := range profRes.Profiles {
		byID[p.UserId] = p
	}
	for _, t := range threads {
		if t == nil {
			continue
		}
		if p, ok := byID[t.UserId]; ok {
			t.AuthorName = p.Name
			t.AuthorUsername = p.Username
			t.AuthorAvatarUrl = p.ProfilePictureUrl
			t.AuthorIsVerified = p.IsVerified
		}
	}
}

func PollToMap(p *threadpb.Poll) map[string]any {
	if p == nil {
		return nil
	}
	opts := make([]map[string]any, 0, len(p.Options))
	for _, o := range p.Options {
		opts = append(opts, map[string]any{
			"id":         o.Id,
			"text":       o.Text,
			"voteCount":  o.VoteCount,
			"percentage": o.Percentage,
		})
	}
	return map[string]any{
		"id":            p.Id,
		"options":       opts,
		"totalVotes":    p.TotalVotes,
		"expiresAt":     p.ExpiresAt,
		"isExpired":     p.IsExpired,
		"votedOptionId": p.VotedOptionId,
	}
}

func ThreadToMap(t *threadpb.Thread) map[string]any {
	if t == nil {
		return nil
	}
	media := make([]map[string]any, 0, len(t.Media))
	for _, m := range t.Media {
		media = append(media, map[string]any{
			"id":        m.Id,
			"url":       m.Url,
			"mediaType": m.MediaType,
			"position":  m.Position,
		})
	}
	return map[string]any{
		"id":               t.Id,
		"userId":           t.UserId,
		"authorName":       t.AuthorName,
		"authorUsername":   t.AuthorUsername,
		"authorAvatarUrl":  t.AuthorAvatarUrl,
		"authorIsVerified": t.AuthorIsVerified,
		"content":          t.Content,
		"replyPermission":  t.ReplyPermission,
		"viewPermission":   t.ViewPermission,
		"categories":       t.Categories,
		"communityId":      t.CommunityId,
		"communityName":    t.CommunityName,
		"isAd":             t.IsAd,
		"scheduledAt":      t.ScheduledAt,
		"createdAt":        t.CreatedAt,
		"likeCount":        t.LikeCount,
		"replyCount":       t.ReplyCount,
		"repostCount":      t.RepostCount,
		"bookmarkCount":    t.BookmarkCount,
		"likedByMe":        t.LikedByMe,
		"repostedByMe":     t.RepostedByMe,
		"bookmarkedByMe":   t.BookmarkedByMe,
		"repostedByName":   t.RepostedByName,
		"parentId":         t.ParentId,
		"isPinned":         t.IsPinned,
		"pinnedAt":         t.PinnedAt,
		"media":            media,
		"poll":             PollToMap(t.Poll),
	}
}

func ThreadsToSlice(threads []*threadpb.Thread) []map[string]any {
	out := make([]map[string]any, 0, len(threads))
	for _, t := range threads {
		out = append(out, ThreadToMap(t))
	}
	return out
}

func InteractionToMap(r *threadpb.InteractionResponse) map[string]any {
	if r == nil {
		return map[string]any{}
	}
	return map[string]any{
		"success":        r.Success,
		"likeCount":      r.LikeCount,
		"repostCount":    r.RepostCount,
		"bookmarkCount":  r.BookmarkCount,
		"likedByMe":      r.LikedByMe,
		"repostedByMe":   r.RepostedByMe,
		"bookmarkedByMe": r.BookmarkedByMe,
	}
}
