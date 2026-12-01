package handler

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/search"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/userpb"
)

type ExploreHandler struct {
	threadClient  threadpb.ThreadServiceClient
	authClient    authpb.AuthServiceClient
	userClient    userpb.UserServiceClient
	threadHandler *ThreadHandler
	log           *slog.Logger
}

func NewExploreHandler(
	threadClient threadpb.ThreadServiceClient,
	authClient authpb.AuthServiceClient,
	userClient userpb.UserServiceClient,
	threadHandler *ThreadHandler,
	log *slog.Logger,
) *ExploreHandler {
	return &ExploreHandler{
		threadClient:  threadClient,
		authClient:    authClient,
		userClient:    userClient,
		threadHandler: threadHandler,
		log:           log,
	}
}

func (h *ExploreHandler) Routes(mux *http.ServeMux, auth func(http.Handler) http.Handler) {
	mux.Handle("GET /api/explore/trending", auth(http.HandlerFunc(h.GetTrending)))
	mux.Handle("GET /api/explore/suggest", auth(http.HandlerFunc(h.SuggestUsers)))
	mux.Handle("GET /api/explore/search", auth(http.HandlerFunc(h.Search)))
}

func (h *ExploreHandler) GetTrending(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 10
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := h.threadClient.GetTrendingHashtags(ctx, &threadpb.GetTrendingHashtagsRequest{
		Limit: int32(limit),
	})
	if err != nil {
		h.log.Error("failed to get trending hashtags", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to fetch trending hashtags"})
		return
	}

	type trendItem struct {
		Hashtag string `json:"hashtag"`
		Count   int64  `json:"count"`
	}

	items := make([]trendItem, 0, len(res.Trends))
	for _, it := range res.Trends {
		items = append(items, trendItem{
			Hashtag: it.Hashtag,
			Count:   it.Count,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"trends": items})
}

func (h *ExploreHandler) SuggestUsers(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{}})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	viewerID := middleware.UserID(r.Context())

	profilesRes, err := h.authClient.SearchProfiles(ctx, &authpb.SearchProfilesRequest{
		Query:  query,
		Limit:  20,
		Offset: 0,
	})
	if err != nil {
		h.log.Error("failed to search profiles for suggest", "error", err, "query", query)
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{}})
		return
	}

	candidates := profilesRes.Profiles
	if len(candidates) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{}})
		return
	}

	var candidateIDs []string
	for _, p := range candidates {
		candidateIDs = append(candidateIDs, p.UserId)
	}

	visibleMap, err := h.threadHandler.FilterVisibleAuthorIDs(ctx, viewerID, candidateIDs)
	if err != nil {
		h.log.Warn("filter visible authors failed during suggest", "error", err)
	}

	type rankedUser struct {
		profile  *authpb.GetProfileResponse
		distance int
	}

	qLower := strings.ToLower(query)
	var ranked []rankedUser
	for _, p := range candidates {
		if !visibleMap[p.UserId] {
			continue
		}

		uLower := strings.ToLower(p.Username)
		nLower := strings.ToLower(p.Name)

		d1 := search.DamerauLevenshtein(qLower, uLower)
		d2 := search.DamerauLevenshtein(qLower, nLower)
		bestDist := d1
		if d2 < bestDist {
			bestDist = d2
		}

		if strings.HasPrefix(uLower, qLower) || strings.HasPrefix(nLower, qLower) {
			bestDist = 0
		}

		ranked = append(ranked, rankedUser{profile: p, distance: bestDist})
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].distance != ranked[j].distance {
			return ranked[i].distance < ranked[j].distance
		}
		if ranked[i].profile.IsVerified != ranked[j].profile.IsVerified {
			return ranked[i].profile.IsVerified
		}
		return ranked[i].profile.Name < ranked[j].profile.Name
	})

	maxResults := 5
	if len(ranked) < maxResults {
		maxResults = len(ranked)
	}

	var results []map[string]any
	for i := 0; i < maxResults; i++ {
		p := ranked[i].profile
		results = append(results, map[string]any{
			"userId":     p.UserId,
			"name":       p.Name,
			"username":   p.Username,
			"avatarUrl":  p.ProfilePictureUrl,
			"isVerified": p.IsVerified,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"users": results})
}

func (h *ExploreHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hashtag := strings.TrimSpace(r.URL.Query().Get("hashtag"))
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "top"
	}
	filter := r.URL.Query().Get("filter")
	category := r.URL.Query().Get("category")
	pageStr := r.URL.Query().Get("page")
	limitStr := r.URL.Query().Get("limit")
	cursor := r.URL.Query().Get("cursor")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}
	page := 1
	if pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	viewerID := middleware.UserID(r.Context())

	switch tab {
	case "people":
		h.searchPeople(ctx, w, q, filter, limit, page, viewerID)
	case "media":
		h.searchMedia(ctx, w, q, hashtag, category, filter, limit, cursor, viewerID)
	case "latest":
		h.searchThreads(ctx, w, q, hashtag, category, filter, "latest", limit, cursor, viewerID)
	case "top":
		fallthrough
	default:
		h.searchTop(ctx, w, q, hashtag, category, filter, limit, cursor, viewerID)
	}
}

func (h *ExploreHandler) searchPeople(ctx context.Context, w http.ResponseWriter, query, filter string, limit, page int, viewerID string) {
	offset := (page - 1) * limit
	profilesRes, err := h.authClient.SearchProfiles(ctx, &authpb.SearchProfilesRequest{
		Query:  query,
		Limit:  int32(limit + 1),
		Offset: int32(offset),
	})
	if err != nil {
		h.log.Error("search people failed", "error", err, "query", query)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to search people"})
		return
	}

	candidates := profilesRes.Profiles
	hasMore := len(candidates) > limit
	if hasMore {
		candidates = candidates[:limit]
	}

	var candidateIDs []string
	for _, p := range candidates {
		candidateIDs = append(candidateIDs, p.UserId)
	}

	visibleMap, _ := h.threadHandler.FilterVisibleAuthorIDs(ctx, viewerID, candidateIDs)

	followingMap := make(map[string]bool)
	if viewerID != "" && len(candidateIDs) > 0 {
		flwRes, err := h.userClient.ListFollowingIDs(ctx, &userpb.ListFollowingIDsRequest{
			UserId: viewerID,
			Limit:  1000,
		})
		if err == nil && flwRes != nil {
			for _, fID := range flwRes.FollowingIds {
				followingMap[fID] = true
			}
		}
	}

	var people []map[string]any
	for _, p := range candidates {
		if !visibleMap[p.UserId] {
			continue
		}

		if filter == "following" && !followingMap[p.UserId] {
			continue
		}
		if filter == "verified" && !p.IsVerified {
			continue
		}

		people = append(people, map[string]any{
			"userId":      p.UserId,
			"name":        p.Name,
			"username":    p.Username,
			"avatarUrl":   p.ProfilePictureUrl,
			"bio":         p.Bio,
			"isVerified":  p.IsVerified,
			"isPrivate":   p.IsPrivate,
			"isFollowing": followingMap[p.UserId],
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"people":  people,
		"page":    page,
		"limit":   limit,
		"hasMore": hasMore,
	})
}

func (h *ExploreHandler) searchMedia(ctx context.Context, w http.ResponseWriter, query, hashtag, category, filter string, limit int, cursor, viewerID string) {
	sortType := "latest"
	threads, nextCursor, hasMore, err := h.fetchFilteredThreads(ctx, query, hashtag, category, filter, sortType, limit*2, cursor, viewerID)
	if err != nil {
		h.log.Error("search media failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to search media"})
		return
	}

	var mediaThreads []map[string]any
	for _, t := range threads {
		content := ""
		if t["content"] != nil {
			content = t["content"].(string)
		}
		if strings.Contains(content, "http") || strings.Contains(content, "/api/uploads/") || strings.Contains(content, ".jpg") || strings.Contains(content, ".png") || strings.Contains(content, ".gif") || strings.Contains(content, ".webp") || strings.Contains(content, ".mp4") {
			mediaThreads = append(mediaThreads, t)
		}
	}

	if len(mediaThreads) > limit {
		mediaThreads = mediaThreads[:limit]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    mediaThreads,
		"nextCursor": nextCursor,
		"hasMore":    hasMore,
	})
}

func (h *ExploreHandler) searchThreads(ctx context.Context, w http.ResponseWriter, query, hashtag, category, filter, sortType string, limit int, cursor, viewerID string) {
	threads, nextCursor, hasMore, err := h.fetchFilteredThreads(ctx, query, hashtag, category, filter, sortType, limit, cursor, viewerID)
	if err != nil {
		h.log.Error("search threads failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to search threads"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    threads,
		"nextCursor": nextCursor,
		"hasMore":    hasMore,
	})
}

func (h *ExploreHandler) searchTop(ctx context.Context, w http.ResponseWriter, query, hashtag, category, filter string, limit int, cursor, viewerID string) {
	var topPeople []map[string]any
	if query != "" && cursor == "" {
		profilesRes, err := h.authClient.SearchProfiles(ctx, &authpb.SearchProfilesRequest{
			Query:  query,
			Limit:  5,
			Offset: 0,
		})
		if err == nil && profilesRes != nil {
			var candidateIDs []string
			for _, p := range profilesRes.Profiles {
				candidateIDs = append(candidateIDs, p.UserId)
			}
			visibleMap, _ := h.threadHandler.FilterVisibleAuthorIDs(ctx, viewerID, candidateIDs)

			followingMap := make(map[string]bool)
			if viewerID != "" && len(candidateIDs) > 0 {
				flwRes, _ := h.userClient.ListFollowingIDs(ctx, &userpb.ListFollowingIDsRequest{
					UserId: viewerID,
					Limit:  500,
				})
				if flwRes != nil {
					for _, fID := range flwRes.FollowingIds {
						followingMap[fID] = true
					}
				}
			}

			for _, p := range profilesRes.Profiles {
				if !visibleMap[p.UserId] {
					continue
				}
				topPeople = append(topPeople, map[string]any{
					"userId":      p.UserId,
					"name":        p.Name,
					"username":    p.Username,
					"avatarUrl":   p.ProfilePictureUrl,
					"bio":         p.Bio,
					"isVerified":  p.IsVerified,
					"isPrivate":   p.IsPrivate,
					"isFollowing": followingMap[p.UserId],
				})
				if len(topPeople) >= 3 {
					break
				}
			}
		}
	}

	threads, nextCursor, hasMore, err := h.fetchFilteredThreads(ctx, query, hashtag, category, filter, "top", limit, cursor, viewerID)
	if err != nil {
		h.log.Error("search top failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to search top"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"people":     topPeople,
		"threads":    threads,
		"nextCursor": nextCursor,
		"hasMore":    hasMore,
	})
}

func (h *ExploreHandler) fetchFilteredThreads(ctx context.Context, query, hashtag, category, filter, sortType string, limit int, cursor, viewerID string) ([]map[string]any, string, bool, error) {
	res, err := h.threadClient.SearchThreads(ctx, &threadpb.SearchThreadsRequest{
		Query:        query,
		Hashtag:      hashtag,
		Category:     category,
		Sort:         sortType,
		ViewerUserId: viewerID,
		Limit:        int32(limit + 5),
		Cursor:       cursor,
	})
	if err != nil {
		return nil, "", false, err
	}

	var authorIDs []string
	for _, t := range res.Threads {
		authorIDs = append(authorIDs, t.UserId)
	}

	visibleMap, err := h.threadHandler.FilterVisibleAuthorIDs(ctx, viewerID, authorIDs)
	if err != nil {
		h.log.Warn("filter visible authors failed during search", "error", err)
	}

	followingMap := make(map[string]bool)
	if viewerID != "" && filter == "following" {
		flwRes, fErr := h.userClient.ListFollowingIDs(ctx, &userpb.ListFollowingIDsRequest{
			UserId: viewerID,
			Limit:  1000,
		})
		if fErr == nil && flwRes != nil {
			for _, fID := range flwRes.FollowingIds {
				followingMap[fID] = true
			}
		}
	}

	var threads []map[string]any
	var lastCursor string
	for _, t := range res.Threads {
		if !visibleMap[t.UserId] {
			continue
		}

		if filter == "following" && !followingMap[t.UserId] {
			continue
		}
		if filter == "verified" && !t.AuthorIsVerified {
			continue
		}

		threads = append(threads, ThreadToMap(t))
		lastCursor = t.CreatedAt
		if len(threads) >= limit {
			break
		}
	}

	return threads, lastCursor, res.HasMore, nil
}
