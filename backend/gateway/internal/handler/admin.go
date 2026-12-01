package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/communitypb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/premiumpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/userpb"
)

type AdminHandler struct {
	auth      authpb.AuthServiceClient
	thread    threadpb.ThreadServiceClient
	user      userpb.UserServiceClient
	community communitypb.CommunityServiceClient
	premium   premiumpb.PremiumServiceClient
	log       *slog.Logger
	rabbit    *rabbitPublisher
}

type rabbitPublisher struct {
	conn *amqp.Connection
	ch   *amqp.Channel
	mu   sync.Mutex
}

func newRabbitPublisher(url string) *rabbitPublisher {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil
	}
	if _, err := ch.QueueDeclare("email", true, false, false, false, nil); err != nil {
		conn.Close()
		return nil
	}
	return &rabbitPublisher{conn: conn, ch: ch}
}

func (p *rabbitPublisher) publishEmail(ctx context.Context, msg map[string]any) error {
	if p == nil || p.ch == nil {
		return nil
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ch.PublishWithContext(ctx, "", "email", false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Body:         body,
	})
}

func NewAdminHandler(auth authpb.AuthServiceClient, thread threadpb.ThreadServiceClient, user userpb.UserServiceClient, community communitypb.CommunityServiceClient, premium premiumpb.PremiumServiceClient, rabbitURL string, log *slog.Logger) *AdminHandler {
	var pub *rabbitPublisher
	if rabbitURL != "" {
		pub = newRabbitPublisher(rabbitURL)
	}
	return &AdminHandler{
		auth:      auth,
		thread:    thread,
		user:      user,
		community: community,
		premium:   premium,
		log:       log,
		rabbit:    pub,
	}
}

func (h *AdminHandler) Routes(mux *http.ServeMux, requireAdmin func(http.Handler) http.Handler) {
	mux.Handle("GET /api/admin/users", requireAdmin(http.HandlerFunc(h.listUsers)))
	mux.Handle("POST /api/admin/users/{id}/ban", requireAdmin(http.HandlerFunc(h.banUser)))
	mux.Handle("POST /api/admin/users/{id}/unban", requireAdmin(http.HandlerFunc(h.unbanUser)))

	mux.Handle("GET /api/admin/reports", requireAdmin(http.HandlerFunc(h.listReports)))
	mux.Handle("POST /api/admin/reports/{id}/resolve", requireAdmin(http.HandlerFunc(h.resolveReport)))

	mux.Handle("GET /api/admin/categories", requireAdmin(http.HandlerFunc(h.listCategories)))
	mux.Handle("POST /api/admin/categories", requireAdmin(http.HandlerFunc(h.createCategory)))
	mux.Handle("PUT /api/admin/categories/{id}", requireAdmin(http.HandlerFunc(h.updateCategory)))
	mux.Handle("DELETE /api/admin/categories/{id}", requireAdmin(http.HandlerFunc(h.deleteCategory)))

	mux.Handle("GET /api/admin/communities/pending", requireAdmin(http.HandlerFunc(h.listPendingCommunities)))
	mux.Handle("POST /api/admin/communities/{id}/review", requireAdmin(http.HandlerFunc(h.reviewCommunity)))

	mux.Handle("GET /api/admin/community-categories", requireAdmin(http.HandlerFunc(h.listCommunityCategories)))
	mux.Handle("POST /api/admin/community-categories", requireAdmin(http.HandlerFunc(h.createCommunityCategory)))
	mux.Handle("PUT /api/admin/community-categories/{id}", requireAdmin(http.HandlerFunc(h.updateCommunityCategory)))
	mux.Handle("DELETE /api/admin/community-categories/{id}", requireAdmin(http.HandlerFunc(h.deleteCommunityCategory)))

	mux.Handle("GET /api/admin/premium/requests", requireAdmin(http.HandlerFunc(h.listPremiumRequests)))
	mux.Handle("POST /api/admin/premium/requests/{id}/review", requireAdmin(http.HandlerFunc(h.reviewPremiumRequest)))
	mux.Handle("POST /api/admin/newsletter", requireAdmin(http.HandlerFunc(h.sendNewsletter)))
}

func (h *AdminHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	res, err := h.auth.AdminListUsers(r.Context(), &authpb.AdminListUsersRequest{
		Query:  q,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		h.log.Error("admin list users failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list users"})
		return
	}

	type UserItem struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		Username      string `json:"username"`
		Name          string `json:"name"`
		AvatarURL     string `json:"avatar_url"`
		IsActive      bool   `json:"is_active"`
		IsBanned      bool   `json:"is_banned"`
		IsDeactivated bool   `json:"is_deactivated"`
		IsAdmin       bool   `json:"is_admin"`
		IsVerified    bool   `json:"is_verified"`
		CreatedAt     string `json:"created_at"`
	}

	items := make([]UserItem, len(res.Users))
	for i, u := range res.Users {
		items[i] = UserItem{
			ID:            u.UserId,
			Email:         u.Email,
			Username:      u.Username,
			Name:          u.Name,
			AvatarURL:     u.ProfilePictureUrl,
			IsActive:      u.IsActive,
			IsBanned:      u.IsBanned,
			IsDeactivated: u.IsDeactivated,
			IsAdmin:       u.IsAdmin,
			IsVerified:    u.IsVerified,
			CreatedAt:     u.CreatedAt,
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"users": items,
		"total": res.Total,
		"page":  page,
		"limit": limit,
	})
}

func (h *AdminHandler) banUser(w http.ResponseWriter, r *http.Request) {
	adminID := middleware.UserID(r.Context())
	targetID := r.PathValue("id")
	if targetID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user id required"})
		return
	}

	res, err := h.auth.AdminBanUser(r.Context(), &authpb.AdminBanUserRequest{
		AdminId:      adminID,
		TargetUserId: targetID,
	})
	if err != nil {
		h.log.Error("admin ban user failed", "error", err, "target", targetID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	go func() {
		uRes, err := h.auth.AdminListUsers(context.Background(), &authpb.AdminListUsersRequest{
			Query: targetID,
			Limit: 1,
		})
		if err == nil && uRes != nil && len(uRes.Users) > 0 {
			for _, u := range uRes.Users {
				if u.UserId == targetID && u.Email != "" {
					_ = h.rabbit.publishEmail(context.Background(), map[string]any{
						"type": "account_banned",
						"to":   u.Email,
					})
					break
				}
			}
		}
	}()

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
	})
}

func (h *AdminHandler) unbanUser(w http.ResponseWriter, r *http.Request) {
	adminID := middleware.UserID(r.Context())
	targetID := r.PathValue("id")
	if targetID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user id required"})
		return
	}

	res, err := h.auth.AdminUnbanUser(r.Context(), &authpb.AdminBanUserRequest{
		AdminId:      adminID,
		TargetUserId: targetID,
	})
	if err != nil {
		h.log.Error("admin unban user failed", "error", err, "target", targetID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
	})
}

func (h *AdminHandler) listPendingCommunities(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit != 25 && limit != 30 && limit != 35 {
		limit = 25
	}

	offset := (page - 1) * limit
	res, err := h.community.ListCommunities(r.Context(), &communitypb.ListCommunitiesRequest{
		Filter: "admin_pending",
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		h.log.Error("list pending communities failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list pending communities"})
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

type reviewCommunityReq struct {
	Action string `json:"action"`
}

func (h *AdminHandler) reviewCommunity(w http.ResponseWriter, r *http.Request) {
	communityID := r.PathValue("id")
	adminID := middleware.UserID(r.Context())

	var req reviewCommunityReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.community.AdminReviewCommunity(r.Context(), &communitypb.AdminReviewCommunityRequest{
		CommunityId: communityID,
		AdminId:     adminID,
		Action:      req.Action,
	})
	if err != nil {
		h.log.Error("review community failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (h *AdminHandler) listCommunityCategories(w http.ResponseWriter, r *http.Request) {
	res, err := h.community.ListCommunityCategories(r.Context(), &communitypb.Empty{})
	if err != nil {
		h.log.Error("list community categories failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list community categories"})
		return
	}
	writeJSON(w, http.StatusOK, res.Categories)
}

type createCommunityCatReq struct {
	Name string `json:"name"`
}

func (h *AdminHandler) createCommunityCategory(w http.ResponseWriter, r *http.Request) {
	var req createCommunityCatReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name cannot be empty"})
		return
	}

	res, err := h.community.CreateCommunityCategory(r.Context(), &communitypb.CategoryActionRequest{
		Name: strings.TrimSpace(req.Name),
	})
	if err != nil {
		h.log.Error("create community category failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, res.Category)
}

func (h *AdminHandler) updateCommunityCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req createCommunityCatReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name cannot be empty"})
		return
	}

	res, err := h.community.UpdateCommunityCategory(r.Context(), &communitypb.UpdateCategoryRequest{
		Id:   id,
		Name: strings.TrimSpace(req.Name),
	})
	if err != nil {
		h.log.Error("update community category failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res.Category)
}

func (h *AdminHandler) deleteCommunityCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.community.DeleteCommunityCategory(r.Context(), &communitypb.DeleteCategoryRequest{
		Id: id,
	})
	if err != nil {
		h.log.Error("delete community category failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *AdminHandler) listPremiumRequests(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")
	if statusFilter == "" {
		statusFilter = "pending"
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 25
	}

	res, err := h.premium.ListVerificationRequests(r.Context(), &premiumpb.ListVerificationRequestsRequest{
		Status: statusFilter,
		Limit:  int32(limit),
		Offset: int32((page - 1) * limit),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to list premium requests")
		return
	}

	uids := make([]string, 0, len(res.Requests))
	for _, reqItem := range res.Requests {
		uids = append(uids, reqItem.UserId)
	}
	profiles := make(map[string]*authpb.GetProfileResponse)
	if len(uids) > 0 {
		pRes, pErr := h.auth.GetProfilesByIDs(r.Context(), &authpb.GetProfilesByIDsRequest{UserIds: uids})
		if pErr == nil && pRes != nil {
			for _, p := range pRes.Profiles {
				profiles[p.UserId] = p
			}
		}
	}

	items := make([]map[string]any, 0, len(res.Requests))
	for _, reqItem := range res.Requests {
		item := map[string]any{
			"id":           reqItem.Id,
			"userId":       reqItem.UserId,
			"reason":       reqItem.Reason,
			"facePhotoUrl": reqItem.FacePhotoUrl,
			"status":       reqItem.Status,
			"createdAt":    reqItem.CreatedAt,
		}
		if p, ok := profiles[reqItem.UserId]; ok {
			item["name"] = p.Name
			item["username"] = p.Username
			item["profilePictureUrl"] = p.ProfilePictureUrl
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"requests": items,
		"total":    res.Total,
		"page":     page,
		"limit":    limit,
	})
}

func (h *AdminHandler) reviewPremiumRequest(w http.ResponseWriter, r *http.Request) {
	reqID := r.PathValue("id")
	adminID := middleware.UserID(r.Context())
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.premium.ReviewVerificationRequest(r.Context(), &premiumpb.ReviewVerificationRequestMsg{
		RequestId: reqID,
		AdminId:   adminID,
		Action:    body.Action,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to review premium request")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
		"request": res.Request,
	})
}


func (h *AdminHandler) listReports(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")
	if statusFilter == "" {
		statusFilter = "pending"
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	res, err := h.user.ListReports(r.Context(), &userpb.ListReportsRequest{
		Status: statusFilter,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		h.log.Error("admin list reports failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list reports"})
		return
	}

	userIDsMap := make(map[string]bool)
	for _, rep := range res.Reports {
		if rep.ReporterId != "" {
			userIDsMap[rep.ReporterId] = true
		}
		if rep.ReportedId != "" {
			userIDsMap[rep.ReportedId] = true
		}
	}

	ids := make([]string, 0, len(userIDsMap))
	for id := range userIDsMap {
		ids = append(ids, id)
	}

	type UserSummary struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
		IsBanned  bool   `json:"is_banned"`
	}

	profilesMap := make(map[string]UserSummary)
	if len(ids) > 0 {
		pRes, err := h.auth.GetProfilesByIDs(r.Context(), &authpb.GetProfilesByIDsRequest{UserIds: ids})
		if err == nil && pRes != nil {
			for _, p := range pRes.Profiles {
				profilesMap[p.UserId] = UserSummary{
					ID:        p.UserId,
					Name:      p.Name,
					Username:  p.Username,
					AvatarURL: p.ProfilePictureUrl,
				}
			}
		}
	}

	type ReportView struct {
		ID         string       `json:"id"`
		ReporterID string       `json:"reporter_id"`
		ReportedID string       `json:"reported_id"`
		Reason     string       `json:"reason"`
		Details    string       `json:"details"`
		Status     string       `json:"status"`
		ReviewedBy string       `json:"reviewed_by,omitempty"`
		ReviewedAt string       `json:"reviewed_at,omitempty"`
		CreatedAt  string       `json:"created_at"`
		Reporter   *UserSummary `json:"reporter,omitempty"`
		Reported   *UserSummary `json:"reported,omitempty"`
	}

	viewItems := make([]ReportView, len(res.Reports))
	for i, rep := range res.Reports {
		rv := ReportView{
			ID:         rep.Id,
			ReporterID: rep.ReporterId,
			ReportedID: rep.ReportedId,
			Reason:     rep.Reason,
			Details:    rep.Details,
			Status:     rep.Status,
			ReviewedBy: rep.ReviewedBy,
			ReviewedAt: rep.ReviewedAt,
			CreatedAt:  rep.CreatedAt,
		}
		if u, ok := profilesMap[rep.ReporterId]; ok {
			rv.Reporter = &u
		}
		if u, ok := profilesMap[rep.ReportedId]; ok {
			rv.Reported = &u
		}
		viewItems[i] = rv
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"reports": viewItems,
		"total":   res.Total,
		"page":    page,
		"limit":   limit,
	})
}

func (h *AdminHandler) resolveReport(w http.ResponseWriter, r *http.Request) {
	adminID := middleware.UserID(r.Context())
	reportID := r.PathValue("id")
	if reportID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "report id required"})
		return
	}

	var reqBody struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	action := strings.ToLower(reqBody.Action)
	if action != "accept" && action != "reject" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be 'accept' or 'reject'"})
		return
	}

	if action == "accept" {
		repRes, err := h.user.ListReports(r.Context(), &userpb.ListReportsRequest{
			Limit: 100,
		})
		var reportedUserID string
		var reporterUserID string
		if err == nil && repRes != nil {
			for _, rItem := range repRes.Reports {
				if rItem.Id == reportID {
					reportedUserID = rItem.ReportedId
					reporterUserID = rItem.ReporterId
					break
				}
			}
		}

		if reportedUserID != "" {
			_, _ = h.auth.AdminBanUser(r.Context(), &authpb.AdminBanUserRequest{
				AdminId:      adminID,
				TargetUserId: reportedUserID,
			})
		}

		resolveRes, err := h.user.ResolveReport(r.Context(), &userpb.ResolveReportRequest{
			ReportId: reportID,
			AdminId:  adminID,
			Action:   "accept",
		})
		if err != nil {
			h.log.Error("resolve report failed", "error", err, "report_id", reportID)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		go func() {
			if reporterUserID != "" {
				uRes, err := h.auth.AdminListUsers(context.Background(), &authpb.AdminListUsersRequest{
					Query: reporterUserID,
					Limit: 1,
				})
				if err == nil && uRes != nil && len(uRes.Users) > 0 {
					for _, u := range uRes.Users {
						if u.UserId == reporterUserID && u.Email != "" {
							_ = h.rabbit.publishEmail(context.Background(), map[string]any{
								"type": "report_accepted",
								"to":   u.Email,
							})
							break
						}
					}
				}
			}
		}()

		writeJSON(w, http.StatusOK, map[string]any{
			"success": resolveRes.Success,
			"message": resolveRes.Message,
		})
		return
	}

	resolveRes, err := h.user.ResolveReport(r.Context(), &userpb.ResolveReportRequest{
		ReportId: reportID,
		AdminId:  adminID,
		Action:   "reject",
	})
	if err != nil {
		h.log.Error("resolve report failed", "error", err, "report_id", reportID)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": resolveRes.Success,
		"message": resolveRes.Message,
	})
}

func (h *AdminHandler) listCategories(w http.ResponseWriter, r *http.Request) {
	res, err := h.thread.GetCategories(r.Context(), &threadpb.GetCategoriesRequest{})
	if err != nil {
		h.log.Error("get categories failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list categories"})
		return
	}

	type CatItem struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	items := make([]CatItem, len(res.Categories))
	for i, c := range res.Categories {
		items[i] = CatItem{ID: c.Id, Name: c.Name}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"categories": items,
	})
}

func (h *AdminHandler) createCategory(w http.ResponseWriter, r *http.Request) {
	var reqBody struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(reqBody.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category name cannot be empty"})
		return
	}

	res, err := h.thread.CreateCategory(r.Context(), &threadpb.CreateCategoryRequest{Name: name})
	if err != nil {
		h.log.Error("create category failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"success": res.Success,
		"message": res.Message,
		"category": map[string]string{
			"id":   res.Category.Id,
			"name": res.Category.Name,
		},
	})
}

func (h *AdminHandler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category id required"})
		return
	}

	var reqBody struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	name := strings.TrimSpace(reqBody.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category name cannot be empty"})
		return
	}

	res, err := h.thread.UpdateCategory(r.Context(), &threadpb.UpdateCategoryRequest{
		Id:   id,
		Name: name,
	})
	if err != nil {
		h.log.Error("update category failed", "error", err, "id", id)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
		"category": map[string]string{
			"id":   res.Category.Id,
			"name": res.Category.Name,
		},
	})
}

func (h *AdminHandler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "category id required"})
		return
	}

	res, err := h.thread.DeleteCategory(r.Context(), &threadpb.DeleteCategoryRequest{Id: id})
	if err != nil {
		h.log.Error("delete category failed", "error", err, "id", id)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": res.Success,
		"message": res.Message,
	})
}

func (h *AdminHandler) sendNewsletter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	subject := strings.TrimSpace(body.Subject)
	content := strings.TrimSpace(body.Body)
	if subject == "" || content == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "subject and body are required"})
		return
	}
	if len(subject) > 200 || len(content) > 10000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "newsletter exceeds maximum length"})
		return
	}
	if h.rabbit == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "email queue is unavailable"})
		return
	}

	const batchSize = 100
	offset := int32(0)
	sentCount := 0
	for {
		res, err := h.auth.AdminListUsers(r.Context(), &authpb.AdminListUsersRequest{
			Limit:  batchSize,
			Offset: offset,
		})
		if err != nil {
			h.log.Error("newsletter user fetch failed", "error", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load newsletter subscribers"})
			return
		}
		if len(res.Users) == 0 {
			break
		}
		for _, u := range res.Users {
			if u.Newsletter && u.IsActive && !u.IsBanned && !u.IsDeactivated && u.Email != "" {
				if err := h.rabbit.publishEmail(r.Context(), map[string]any{
					"type":    "newsletter",
					"to":      u.Email,
					"subject": subject,
					"body":    content,
				}); err != nil {
					h.log.Error("newsletter publish failed", "error", err)
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to queue newsletter"})
					return
				}
				sentCount++
			}
		}
		if len(res.Users) < batchSize {
			break
		}
		offset += batchSize
	}

	h.log.Info("newsletter queued", "recipients", sentCount)
	writeJSON(w, http.StatusOK, map[string]any{
		"success":    true,
		"recipients": sentCount,
	})
}

