package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/communitypb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CommunityHandler struct {
	community communitypb.CommunityServiceClient
	auth      authpb.AuthServiceClient
	thread    threadpb.ThreadServiceClient
	jwtSecret string
	log       *slog.Logger
}

func NewCommunityHandler(community communitypb.CommunityServiceClient, auth authpb.AuthServiceClient, thread threadpb.ThreadServiceClient, jwtSecret string, log *slog.Logger) *CommunityHandler {
	return &CommunityHandler{
		community: community,
		auth:      auth,
		thread:    thread,
		jwtSecret: jwtSecret,
		log:       log,
	}
}

func (h *CommunityHandler) Routes(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler) {
	mux.Handle("POST /api/communities", requireAuth(http.HandlerFunc(h.createCommunity)))
	mux.Handle("GET /api/communities", http.HandlerFunc(h.listCommunities))
	mux.Handle("GET /api/communities/{id}", http.HandlerFunc(h.getCommunity))
	mux.Handle("POST /api/communities/{id}/join", requireAuth(http.HandlerFunc(h.requestJoin)))
	mux.Handle("GET /api/communities/{id}/members", http.HandlerFunc(h.listMembers))
	mux.Handle("POST /api/communities/{id}/members/{userId}/review", requireAuth(http.HandlerFunc(h.reviewJoinRequest)))
	mux.Handle("POST /api/communities/{id}/members/{userId}/role", requireAuth(http.HandlerFunc(h.updateMemberRole)))
	mux.Handle("GET /api/communities/{id}/threads", http.HandlerFunc(h.listCommunityThreads))
	mux.HandleFunc("GET /api/community-categories", h.listCategories)
}

type createCommunityReq struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IconURL     string   `json:"iconUrl"`
	BannerURL   string   `json:"bannerUrl"`
	CategoryIDs []string `json:"categoryIds"`
	Rules       []string `json:"rules"`
}

func (h *CommunityHandler) createCommunity(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req createCommunityReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Description) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and description are required"})
		return
	}
	if strings.TrimSpace(req.IconURL) == "" || strings.TrimSpace(req.BannerURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "icon and banner are required"})
		return
	}
	if len(req.CategoryIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one category is required"})
		return
	}
	if len(req.Rules) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one rule is required"})
		return
	}

	res, err := h.community.CreateCommunity(r.Context(), &communitypb.CreateCommunityRequest{
		CreatorId:   userID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		IconUrl:     strings.TrimSpace(req.IconURL),
		BannerUrl:   strings.TrimSpace(req.BannerURL),
		Categories:  req.CategoryIDs,
		Rules:       req.Rules,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.AlreadyExists:
				writeJSON(w, http.StatusConflict, map[string]string{"error": st.Message()})
				return
			case codes.InvalidArgument:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
				return
			}
		}
		h.log.Error("create community failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create community"})
		return
	}

	writeJSON(w, http.StatusCreated, res.Community)
}

func (h *CommunityHandler) extractUserID(r *http.Request) string {
	raw, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !found || raw == "" {
		return ""
	}
	claims := &jwt.RegisteredClaims{}
	tok, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(*jwt.Token) (any, error) { return []byte(h.jwtSecret), nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer("ay-auth"),
	)
	if err != nil || !tok.Valid {
		return ""
	}
	return claims.Subject
}

func (h *CommunityHandler) listCommunities(w http.ResponseWriter, r *http.Request) {
	viewerID := h.extractUserID(r)

	filter := r.URL.Query().Get("filter")
	q := r.URL.Query().Get("q")
	categoryID := r.URL.Query().Get("category")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit != 25 && limit != 30 && limit != 35 {
		limit = 25
	}

	res, err := h.community.ListCommunities(r.Context(), &communitypb.ListCommunitiesRequest{
		ViewerUserId: viewerID,
		Filter:       filter,
		Query:        q,
		Category:     categoryID,
		Limit:        int32(limit),
		Offset:       int32((page - 1) * limit),
	})
	if err != nil {
		h.log.Error("list communities failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list communities"})
		return
	}

	hasMore := int64(page*limit) < res.Total
	writeJSON(w, http.StatusOK, map[string]any{
		"communities": res.Communities,
		"total":       res.Total,
		"page":        page,
		"limit":       limit,
		"hasMore":     hasMore,
	})
}

func (h *CommunityHandler) getCommunity(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	if communityID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "community id required"})
		return
	}

	viewerID := h.extractUserID(r)

	res, err := h.community.GetCommunity(r.Context(), &communitypb.GetCommunityRequest{
		CommunityId:  communityID,
		ViewerUserId: viewerID,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "community not found"})
			return
		}
		h.log.Error("get community failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to get community"})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *CommunityHandler) requestJoin(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	userID := middleware.UserID(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	res, err := h.community.RequestJoin(r.Context(), &communitypb.JoinActionRequest{
		CommunityId: communityID,
		UserId:      userID,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.NotFound:
				writeJSON(w, http.StatusNotFound, map[string]string{"error": st.Message()})
				return
			case codes.AlreadyExists:
				writeJSON(w, http.StatusConflict, map[string]string{"error": st.Message()})
				return
			case codes.FailedPrecondition:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
				return
			}
		}
		h.log.Error("request join failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to request join"})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *CommunityHandler) listMembers(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	roleFilter := r.URL.Query().Get("roleFilter")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit != 25 && limit != 30 && limit != 35 {
		limit = 25
	}

	res, err := h.community.ListMembers(r.Context(), &communitypb.ListMembersRequest{
		CommunityId: communityID,
		RoleFilter:  roleFilter,
		Limit:       int32(limit),
		Offset:      int32((page - 1) * limit),
	})
	if err != nil {
		h.log.Error("list members failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list members"})
		return
	}

	type enrichedMember struct {
		UserId            string `json:"userId"`
		Username          string `json:"username"`
		Name              string `json:"name"`
		ProfilePictureUrl string `json:"profilePictureUrl"`
		Role              string `json:"role"`
		Status            string `json:"status"`
		JoinedAt          string `json:"joinedAt"`
	}

	userIDs := make([]string, 0, len(res.Members))
	for _, m := range res.Members {
		userIDs = append(userIDs, m.UserId)
	}

	profilesMap := make(map[string]*authpb.GetProfileResponse)
	if len(userIDs) > 0 {
		pRes, err := h.auth.GetProfilesByIDs(r.Context(), &authpb.GetProfilesByIDsRequest{UserIds: userIDs})
		if err == nil && pRes != nil {
			for _, p := range pRes.Profiles {
				profilesMap[p.UserId] = p
			}
		}
	}

	var enriched []enrichedMember
	for _, m := range res.Members {
		em := enrichedMember{
			UserId:   m.UserId,
			Role:     m.Role,
			Status:   m.Status,
			JoinedAt: m.JoinedAt,
		}
		if p, ok := profilesMap[m.UserId]; ok {
			em.Username = p.Username
			em.Name = p.Name
			em.ProfilePictureUrl = p.ProfilePictureUrl
		}
		enriched = append(enriched, em)
	}

	hasMore := int64(page*limit) < res.Total
	writeJSON(w, http.StatusOK, map[string]any{
		"members": enriched,
		"total":   res.Total,
		"page":    page,
		"limit":   limit,
		"hasMore": hasMore,
	})
}

type reviewJoinReq struct {
	Action string `json:"action"`
}

func (h *CommunityHandler) reviewJoinRequest(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	targetUserID := r.PathValue("userId")
	reviewerID := middleware.UserID(r.Context())
	if reviewerID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req reviewJoinReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.community.ReviewJoinRequest(r.Context(), &communitypb.ReviewJoinActionRequest{
		CommunityId:  communityID,
		TargetUserId: targetUserID,
		ReviewerId:   reviewerID,
		Action:       req.Action,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.PermissionDenied:
				writeJSON(w, http.StatusForbidden, map[string]string{"error": st.Message()})
				return
			case codes.NotFound:
				writeJSON(w, http.StatusNotFound, map[string]string{"error": st.Message()})
				return
			case codes.InvalidArgument:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
				return
			}
		}
		h.log.Error("review join request failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to review join request"})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

type updateRoleReq struct {
	Role string `json:"role"`
}

func (h *CommunityHandler) updateMemberRole(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	targetUserID := r.PathValue("userId")
	actorID := middleware.UserID(r.Context())
	if actorID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req updateRoleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.community.UpdateMemberRole(r.Context(), &communitypb.UpdateMemberRoleRequest{
		CommunityId:  communityID,
		TargetUserId: targetUserID,
		OwnerId:      actorID,
		NewRole:      req.Role,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok {
			switch st.Code() {
			case codes.PermissionDenied:
				writeJSON(w, http.StatusForbidden, map[string]string{"error": st.Message()})
				return
			case codes.NotFound:
				writeJSON(w, http.StatusNotFound, map[string]string{"error": st.Message()})
				return
			case codes.InvalidArgument:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
				return
			}
		}
		h.log.Error("update member role failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update member role"})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *CommunityHandler) listCategories(w http.ResponseWriter, r *http.Request) {
	res, err := h.community.ListCommunityCategories(r.Context(), &communitypb.Empty{})
	if err != nil {
		h.log.Error("list community categories failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list categories"})
		return
	}
	writeJSON(w, http.StatusOK, res.Categories)
}

func (h *CommunityHandler) listCommunityThreads(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	if communityID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "community id required"})
		return
	}

	viewerID := h.extractUserID(r)
	sortParam := r.URL.Query().Get("sort")
	cursor := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")
	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	res, err := h.thread.SearchThreads(r.Context(), &threadpb.SearchThreadsRequest{
		Category:     "community:" + communityID,
		Sort:         sortParam,
		ViewerUserId: viewerID,
		Limit:        int32(limit),
		Cursor:       cursor,
	})
	if err != nil {
		h.log.Error("list community threads failed", "error", err, "community_id", communityID)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list community threads"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"threads":    ThreadsToSlice(res.Threads),
		"nextCursor": res.NextCursor,
		"hasMore":    res.HasMore,
	})
}
