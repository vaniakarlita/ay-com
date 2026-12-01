package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/premiumpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PremiumHandler struct {
	premium premiumpb.PremiumServiceClient
	log     *slog.Logger
}

func NewPremiumHandler(premium premiumpb.PremiumServiceClient, log *slog.Logger) *PremiumHandler {
	return &PremiumHandler{premium: premium, log: log}
}

func (h *PremiumHandler) Routes(mux *http.ServeMux, authMiddleware func(http.Handler) http.Handler) {
	mux.Handle("GET /api/premium/status", authMiddleware(http.HandlerFunc(h.getStatus)))
	mux.Handle("POST /api/premium/verify", authMiddleware(http.HandlerFunc(h.submitVerification)))
	mux.Handle("POST /api/premium/checkout", authMiddleware(http.HandlerFunc(h.createCheckout)))
	mux.Handle("GET /api/premium/payments", authMiddleware(http.HandlerFunc(h.getPaymentHistory)))
}

func (h *PremiumHandler) WebhookRoute(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/premium/webhook", h.handleWebhook)
}

func (h *PremiumHandler) getStatus(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	res, err := h.premium.GetPremiumStatus(r.Context(), &premiumpb.GetPremiumStatusRequest{
		UserId: userID,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to get premium status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"verificationStatus": res.VerificationStatus,
		"isPremium":          res.IsPremium,
		"plan":               res.Plan,
		"expiresAt":          res.ExpiresAt,
	})
}

func (h *PremiumHandler) submitVerification(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	var body struct {
		NationalID   string `json:"nationalId"`
		Reason       string `json:"reason"`
		FacePhotoURL string `json:"facePhotoUrl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.premium.SubmitVerification(r.Context(), &premiumpb.SubmitVerificationRequest{
		UserId:       userID,
		NationalId:   strings.TrimSpace(body.NationalID),
		Reason:       strings.TrimSpace(body.Reason),
		FacePhotoUrl: strings.TrimSpace(body.FacePhotoURL),
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.AlreadyExists {
			writeJSON(w, http.StatusConflict, map[string]string{"error": st.Message()})
			return
		}
		writeGRPCError(w, err, "failed to submit verification")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"success": res.Success,
		"message": res.Message,
		"request": res.Request,
	})
}

func (h *PremiumHandler) createCheckout(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	var body struct {
		Plan       string `json:"plan"`
		SuccessURL string `json:"successUrl"`
		CancelURL  string `json:"cancelUrl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	res, err := h.premium.CreateCheckoutSession(r.Context(), &premiumpb.CreateCheckoutSessionRequest{
		UserId:     userID,
		Plan:       strings.TrimSpace(body.Plan),
		SuccessUrl: strings.TrimSpace(body.SuccessURL),
		CancelUrl:  strings.TrimSpace(body.CancelURL),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to create checkout session")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"checkoutUrl": res.CheckoutUrl,
		"sessionId":   res.SessionId,
	})
}

func (h *PremiumHandler) handleWebhook(w http.ResponseWriter, r *http.Request) {
	sig := r.Header.Get("Stripe-Signature")
	if strings.TrimSpace(sig) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing Stripe-Signature header"})
		return
	}

	const maxWebhookBytes = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBytes)
	payload, err := io.ReadAll(r.Body)
	if err != nil || len(payload) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid webhook payload"})
		return
	}

	res, err := h.premium.HandleStripeWebhook(r.Context(), &premiumpb.HandleStripeWebhookRequest{
		Payload:   payload,
		Signature: sig,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.InvalidArgument {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": st.Message()})
			return
		}
		h.log.Error("stripe webhook processing failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "webhook processing failed"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"received": res.Success})
}

func (h *PremiumHandler) getPaymentHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserID(r.Context())
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	res, err := h.premium.GetPaymentHistory(r.Context(), &premiumpb.GetPaymentHistoryRequest{
		UserId: userID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to get payment history")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"payments": res.Payments,
		"total":    res.Total,
	})
}
