package handler

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vaniakarlita/ay-com/backend/gateway/communitypb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
)

type AIHandler struct {
	aiURL          string
	internalSecret string
	thread         threadpb.ThreadServiceClient
	community      communitypb.CommunityServiceClient
	threadHandler  *ThreadHandler
	httpClient     *http.Client
	log            *slog.Logger
}

func NewAIHandler(
	aiURL string,
	internalSecret string,
	thread threadpb.ThreadServiceClient,
	community communitypb.CommunityServiceClient,
	threadHandler *ThreadHandler,
	log *slog.Logger,
) *AIHandler {
	return &AIHandler{
		aiURL:          strings.TrimRight(aiURL, "/"),
		internalSecret: internalSecret,
		thread:         thread,
		community:      community,
		threadHandler:  threadHandler,
		httpClient:     &http.Client{Timeout: 30 * time.Second},
		log:            log,
	}
}

func (h *AIHandler) Routes(mux *http.ServeMux, authMiddleware func(http.Handler) http.Handler) {
	mux.Handle("POST /api/ai/chat", authMiddleware(http.HandlerFunc(h.chat)))
	mux.Handle("GET /api/ai/chat/history", authMiddleware(http.HandlerFunc(h.chatHistory)))
	mux.Handle("DELETE /api/ai/chat/history", authMiddleware(http.HandlerFunc(h.clearHistory)))

	mux.Handle("GET /api/threads/{id}/notes", authMiddleware(http.HandlerFunc(h.getNotes)))
	mux.Handle("POST /api/threads/{id}/notes", authMiddleware(http.HandlerFunc(h.addNote)))
	mux.Handle("POST /api/notes/{noteId}/rate", authMiddleware(http.HandlerFunc(h.rateNote)))
}

func (h *AIHandler) InternalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/ai/filter-threads", h.filterThreads)
}

func (h *AIHandler) filterThreads(w http.ResponseWriter, r *http.Request) {
	provided := r.Header.Get("X-Internal-Secret")
	if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(h.internalSecret)) != 1 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}

	var body struct {
		ViewerID  string   `json:"viewerId"`
		ThreadIDs []string `json:"threadIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	type candidate struct {
		id          string
		authorID    string
		communityID string
	}
	var loaded []candidate
	authorSet := make(map[string]bool)
	commSet := make(map[string]bool)

	for _, tid := range body.ThreadIDs {
		tRes, err := h.thread.GetThread(r.Context(), &threadpb.GetThreadRequest{
			ThreadId:     tid,
			ViewerUserId: body.ViewerID,
		})
		if err != nil || tRes == nil || tRes.Thread == nil {
			continue
		}
		loaded = append(loaded, candidate{
			id:          tid,
			authorID:    tRes.Thread.UserId,
			communityID: tRes.Thread.CommunityId,
		})
		authorSet[tRes.Thread.UserId] = true
		if tRes.Thread.CommunityId != "" {
			commSet[tRes.Thread.CommunityId] = true
		}
	}

	var authorIDs []string
	for aid := range authorSet {
		authorIDs = append(authorIDs, aid)
	}
	visibleAuthors := make(map[string]bool)
	if h.threadHandler != nil && len(authorIDs) > 0 {
		visMap, err := h.threadHandler.FilterVisibleAuthorIDs(r.Context(), body.ViewerID, authorIDs)
		if err == nil {
			visibleAuthors = visMap
		}
	}

	joinedComms := make(map[string]bool)
	if len(commSet) > 0 && body.ViewerID != "" && h.community != nil {
		var cids []string
		for cid := range commSet {
			cids = append(cids, cid)
		}
		cRes, err := h.community.CheckMembershipsBatch(r.Context(), &communitypb.CheckMembershipsBatchRequest{
			UserId:       body.ViewerID,
			CommunityIds: cids,
		})
		if err == nil && cRes != nil {
			for _, cid := range cRes.JoinedCommunityIds {
				joinedComms[cid] = true
			}
		}
	}

	visibleThreadIDs := make([]string, 0, len(loaded))
	for _, c := range loaded {
		if !visibleAuthors[c.authorID] {
			continue
		}
		if c.communityID != "" && !joinedComms[c.communityID] {
			continue
		}
		visibleThreadIDs = append(visibleThreadIDs, c.id)
	}

	writeJSON(w, http.StatusOK, map[string]any{"visibleThreadIds": visibleThreadIDs})
}

func (h *AIHandler) forward(w http.ResponseWriter, r *http.Request, method, path string, payload any) {
	var bodyReader io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(r.Context(), method, h.aiURL+path, bodyReader)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create ai request"})
		return
	}
	req.Header.Set("X-Internal-Secret", h.internalSecret)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := h.httpClient.Do(req)
	if err != nil {
		h.log.Error("ai-service request failed", "error", err, "path", path)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "AI service unavailable"})
		return
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBytes)
}

func (h *AIHandler) chat(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	var body struct {
		Question string `json:"question"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	h.forward(w, r, http.MethodPost, "/chat", map[string]any{
		"userId":   userID,
		"question": body.Question,
	})
}

func (h *AIHandler) chatHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	h.forward(w, r, http.MethodGet, "/chat/history?userId="+url.QueryEscape(userID), nil)
}

func (h *AIHandler) clearHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	h.forward(w, r, http.MethodDelete, "/chat/history?userId="+url.QueryEscape(userID), nil)
}

func (h *AIHandler) getNotes(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	h.forward(w, r, http.MethodGet, "/notes/"+url.PathEscape(threadID)+"?viewerId="+url.QueryEscape(userID), nil)
}

func (h *AIHandler) addNote(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	threadID := r.PathValue("id")
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	h.forward(w, r, http.MethodPost, "/notes/"+url.PathEscape(threadID), map[string]any{
		"userId":  userID,
		"content": body.Content,
	})
}

func (h *AIHandler) rateNote(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	noteID := r.PathValue("noteId")
	var body struct {
		IsHelpful bool `json:"isHelpful"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	h.forward(w, r, http.MethodPost, "/notes/"+url.PathEscape(noteID)+"/rate", map[string]any{
		"userId":    userID,
		"isHelpful": body.IsHelpful,
	})
}
