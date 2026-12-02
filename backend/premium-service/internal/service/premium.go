package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/checkout/session"
	"github.com/stripe/stripe-go/v81/webhook"
	"github.com/vaniakarlita/ay-com/backend/premium-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/crypto"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/premium-service/premiumpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var nikRegex = regexp.MustCompile(`^\d{16}$`)

type AuthClient interface {
	SetVerified(ctx context.Context, in *authpb.SetVerifiedRequest, opts ...grpc.CallOption) (*authpb.AdminUserActionResponse, error)
	AdminListUsers(ctx context.Context, in *authpb.AdminListUsersRequest, opts ...grpc.CallOption) (*authpb.AdminListUsersResponse, error)
}

type CheckoutCreator interface {
	CreateSession(plan, userID, successURL, cancelURL string, amountCents int64, priceID string) (sessionID string, checkoutURL string, err error)
}

type StripeCheckoutCreator struct {
	secretKey string
}

func NewStripeCheckoutCreator(secretKey string) *StripeCheckoutCreator {
	stripe.Key = secretKey
	return &StripeCheckoutCreator{secretKey: secretKey}
}

func (s *StripeCheckoutCreator) CreateSession(plan, userID, successURL, cancelURL string, amountCents int64, priceID string) (string, string, error) {
	var lineItem *stripe.CheckoutSessionLineItemParams
	if priceID != "" {
		lineItem = &stripe.CheckoutSessionLineItemParams{
			Price:    stripe.String(priceID),
			Quantity: stripe.Int64(1),
		}
	} else {
		name := "AY.com Premium (Monthly)"
		if plan == "yearly" {
			name = "AY.com Premium (Yearly)"
		}
		lineItem = &stripe.CheckoutSessionLineItemParams{
			PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
				Currency:   stripe.String("usd"),
				UnitAmount: stripe.Int64(amountCents),
				ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
					Name: stripe.String(name),
				},
			},
			Quantity: stripe.Int64(1),
		}
	}

	params := &stripe.CheckoutSessionParams{
		Mode:       stripe.String(string(stripe.CheckoutSessionModePayment)),
		SuccessURL: stripe.String(successURL),
		CancelURL:  stripe.String(cancelURL),
		LineItems:  []*stripe.CheckoutSessionLineItemParams{lineItem},
		Metadata: map[string]string{
			"user_id": userID,
			"plan":    plan,
		},
	}

	sess, err := session.New(params)
	if err != nil {
		return "", "", err
	}
	return sess.ID, sess.URL, nil
}

type planConfig struct {
	amountCents int64
	duration    time.Duration
	priceID     string
}

type PremiumService struct {
	premiumpb.UnimplementedPremiumServiceServer
	repo          repository.PremiumRepository
	auth          AuthClient
	checkout      CheckoutCreator
	notifier      *notifier.Publisher
	encryptionKey string
	webhookSecret string
	supabaseBase  string
	supabaseBkt   string
	plans         map[string]planConfig
	log           *slog.Logger
}

func NewPremiumService(
	repo repository.PremiumRepository,
	auth AuthClient,
	checkout CheckoutCreator,
	pub *notifier.Publisher,
	encryptionKey, webhookSecret, supabaseURL, supabaseBucket, monthlyPriceID, yearlyPriceID string,
	log *slog.Logger,
) *PremiumService {
	return &PremiumService{
		repo:          repo,
		auth:          auth,
		checkout:      checkout,
		notifier:      pub,
		encryptionKey: encryptionKey,
		webhookSecret: webhookSecret,
		supabaseBase:  strings.TrimRight(supabaseURL, "/"),
		supabaseBkt:   strings.Trim(supabaseBucket, "/"),
		plans: map[string]planConfig{
			"monthly": {amountCents: 499, duration: 30 * 24 * time.Hour, priceID: monthlyPriceID},
			"yearly":  {amountCents: 4999, duration: 365 * 24 * time.Hour, priceID: yearlyPriceID},
		},
		log: log,
	}
}

func (s *PremiumService) validateFacePhotoURL(raw string) error {
	if raw == "" {
		return errors.New("face_photo_url is required")
	}
	if strings.HasPrefix(raw, "/api/uploads/files/") ||
		((strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")) && strings.Contains(raw, "/api/uploads/files/")) {
		return nil
	}
	if s.supabaseBase != "" && s.supabaseBkt != "" {
		pubPrefix := s.supabaseBase + "/storage/v1/object/public/" + s.supabaseBkt + "/"
		signPrefix := s.supabaseBase + "/storage/v1/object/sign/" + s.supabaseBkt + "/"
		if !strings.HasPrefix(raw, pubPrefix) && !strings.HasPrefix(raw, signPrefix) {
			return errors.New("face_photo_url must belong to the application storage bucket")
		}
		return nil
	}
	if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
		return errors.New("invalid face_photo_url")
	}
	return nil
}

func toProtoVerification(v *repository.VerificationModel) *premiumpb.VerificationItem {
	if v == nil {
		return nil
	}
	reviewedAt := ""
	if v.ReviewedAt != nil {
		reviewedAt = v.ReviewedAt.Format(time.RFC3339)
	}
	return &premiumpb.VerificationItem{
		Id:           v.ID,
		UserId:       v.UserID,
		Reason:       v.Reason,
		FacePhotoUrl: v.FacePhotoURL,
		Status:       v.Status,
		ReviewedBy:   v.ReviewedBy,
		ReviewedAt:   reviewedAt,
		CreatedAt:    v.CreatedAt.Format(time.RFC3339),
	}
}

func (s *PremiumService) lookupUserEmail(ctx context.Context, userID string) string {
	if s.auth == nil || userID == "" {
		return ""
	}
	res, err := s.auth.AdminListUsers(ctx, &authpb.AdminListUsersRequest{Limit: 100})
	if err != nil || res == nil {
		return ""
	}
	for _, u := range res.Users {
		if u.UserId == userID {
			return u.Email
		}
	}
	return ""
}

func (s *PremiumService) SubmitVerification(ctx context.Context, req *premiumpb.SubmitVerificationRequest) (*premiumpb.VerificationResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	nik := strings.TrimSpace(req.NationalId)
	if !nikRegex.MatchString(nik) {
		return nil, status.Error(codes.InvalidArgument, "national_id must be exactly 16 digits")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	}
	photoURL := strings.TrimSpace(req.FacePhotoUrl)
	if err := s.validateFacePhotoURL(photoURL); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	encryptedNIK, err := crypto.Encrypt(nik, s.encryptionKey)
	if err != nil {
		s.log.Error("encrypt national id failed", "error", err)
		return nil, status.Error(codes.Internal, "failed to secure verification data")
	}

	v, err := s.repo.CreateVerification(ctx, req.UserId, encryptedNIK, reason, photoURL)
	if err != nil {
		if errors.Is(err, repository.ErrAlreadyActiveOrPending) {
			return nil, status.Error(codes.AlreadyExists, err.Error())
		}
		return nil, status.Error(codes.Internal, "failed to submit verification")
	}

	return &premiumpb.VerificationResponse{
		Success: true,
		Message: "Verification request submitted for admin review",
		Request: toProtoVerification(v),
	}, nil
}

func (s *PremiumService) GetPremiumStatus(ctx context.Context, req *premiumpb.GetPremiumStatusRequest) (*premiumpb.PremiumStatusResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	verifStatus := "none"
	v, err := s.repo.GetLatestVerification(ctx, req.UserId)
	if err == nil && v != nil {
		verifStatus = v.Status
	}

	sub, err := s.repo.GetActiveSubscription(ctx, req.UserId)
	isPremium := false
	plan := ""
	expiresAt := ""
	if err == nil && sub != nil {
		isPremium = true
		plan = sub.Plan
		expiresAt = sub.ExpiresAt.Format(time.RFC3339)
	}

	return &premiumpb.PremiumStatusResponse{
		VerificationStatus: verifStatus,
		IsPremium:          isPremium,
		Plan:               plan,
		ExpiresAt:          expiresAt,
	}, nil
}

func (s *PremiumService) ListVerificationRequests(ctx context.Context, req *premiumpb.ListVerificationRequestsRequest) (*premiumpb.ListVerificationRequestsResponse, error) {
	list, total, err := s.repo.ListVerifications(ctx, req.Status, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list verification requests")
	}

	items := make([]*premiumpb.VerificationItem, len(list))
	for i, v := range list {
		items[i] = toProtoVerification(v)
	}
	return &premiumpb.ListVerificationRequestsResponse{
		Requests: items,
		Total:    total,
	}, nil
}

func (s *PremiumService) ReviewVerificationRequest(ctx context.Context, req *premiumpb.ReviewVerificationRequestMsg) (*premiumpb.VerificationResponse, error) {
	if req.RequestId == "" || req.AdminId == "" {
		return nil, status.Error(codes.InvalidArgument, "request_id and admin_id are required")
	}

	var newStatus string
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "approve":
		newStatus = "approved"
	case "reject":
		newStatus = "rejected"
	default:
		return nil, status.Error(codes.InvalidArgument, "action must be approve or reject")
	}

	v, err := s.repo.ReviewVerification(ctx, req.RequestId, req.AdminId, newStatus)
	if err != nil {
		if errors.Is(err, repository.ErrAlreadyReviewed) {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		return nil, status.Error(codes.Internal, "failed to review verification request")
	}

	if s.notifier != nil {
		go func(uid, st string) {
			email := s.lookupUserEmail(context.Background(), uid)
			if email != "" {
				s.notifier.PublishEmail(context.Background(), map[string]any{
					"type":   "premium_verification_" + st,
					"to":     email,
					"status": st,
				})
			}
		}(v.UserID, newStatus)
	}

	return &premiumpb.VerificationResponse{
		Success: true,
		Message: "Verification request " + newStatus,
		Request: toProtoVerification(v),
	}, nil
}

func (s *PremiumService) CreateCheckoutSession(ctx context.Context, req *premiumpb.CreateCheckoutSessionRequest) (*premiumpb.CreateCheckoutSessionResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	planKey := strings.ToLower(strings.TrimSpace(req.Plan))
	planCfg, ok := s.plans[planKey]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "plan must be monthly or yearly")
	}

	v, err := s.repo.GetLatestVerification(ctx, req.UserId)
	if err != nil || v == nil || v.Status != "approved" {
		return nil, status.Error(codes.FailedPrecondition, "identity verification must be approved before subscribing")
	}

	successURL := strings.TrimSpace(req.SuccessUrl)
	if successURL == "" {
		successURL = "http://localhost:5173/premium?checkout=success"
	}
	cancelURL := strings.TrimSpace(req.CancelUrl)
	if cancelURL == "" {
		cancelURL = "http://localhost:5173/premium?checkout=canceled"
	}

	sessionID, checkoutURL, err := s.checkout.CreateSession(planKey, req.UserId, successURL, cancelURL, planCfg.amountCents, planCfg.priceID)
	if err != nil {
		s.log.Error("create stripe checkout session failed", "error", err)
		return nil, status.Error(codes.Internal, "failed to create checkout session")
	}

	if err := s.repo.CreatePendingPayment(ctx, req.UserId, planKey, planCfg.amountCents, "usd", sessionID); err != nil {
		s.log.Error("record pending payment failed", "error", err)
		return nil, status.Error(codes.Internal, "failed to record payment")
	}

	return &premiumpb.CreateCheckoutSessionResponse{
		CheckoutUrl: checkoutURL,
		SessionId:   sessionID,
	}, nil
}

func (s *PremiumService) HandleStripeWebhook(ctx context.Context, req *premiumpb.HandleStripeWebhookRequest) (*premiumpb.ActionResponse, error) {
	if len(req.Payload) == 0 || req.Signature == "" {
		return nil, status.Error(codes.InvalidArgument, "payload and signature are required")
	}

	ev, err := webhook.ConstructEvent(req.Payload, req.Signature, s.webhookSecret)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid stripe webhook signature")
	}

	switch ev.Type {
	case "checkout.session.completed":
		var cs stripe.CheckoutSession
		if err := json.Unmarshal(ev.Data.Raw, &cs); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid checkout session payload")
		}
		planKey := strings.ToLower(cs.Metadata["plan"])
		planCfg, ok := s.plans[planKey]
		if !ok {
			planCfg = s.plans["monthly"]
		}

		piID := ""
		if cs.PaymentIntent != nil {
			piID = cs.PaymentIntent.ID
		}

		userID, plan, amountCents, currency, expiresAt, alreadyProcessed, err := s.repo.CompleteCheckout(ctx, cs.ID, piID, planCfg.duration)
		if err != nil {
			s.log.Error("complete checkout failed", "error", err, "session_id", cs.ID)
			return nil, status.Error(codes.Internal, "failed to complete checkout")
		}

		if s.auth != nil {
			if _, err := s.auth.SetVerified(ctx, &authpb.SetVerifiedRequest{
				UserId:     userID,
				IsVerified: true,
			}); err != nil {
				s.log.Error("set verified failed during webhook", "error", err, "user_id", userID)
				return nil, status.Error(codes.Internal, "failed to activate verified status")
			}
		}

		if !alreadyProcessed && s.notifier != nil {
			go func(uid, p string, amt int64, cur string, exp time.Time) {
				email := s.lookupUserEmail(context.Background(), uid)
				if email != "" {
					s.notifier.PublishEmail(context.Background(), map[string]any{
						"type":        "payment_receipt",
						"to":          email,
						"plan":        p,
						"amountCents": amt,
						"currency":    cur,
						"expiresAt":   exp.Format(time.RFC3339),
					})
				}
			}(userID, plan, amountCents, currency, expiresAt)
		}

	case "checkout.session.expired":
		var cs stripe.CheckoutSession
		if err := json.Unmarshal(ev.Data.Raw, &cs); err == nil && cs.ID != "" {
			_ = s.repo.MarkPaymentStatus(ctx, cs.ID, "canceled")
		}

	case "payment_intent.payment_failed":
		var pi stripe.PaymentIntent
		if err := json.Unmarshal(ev.Data.Raw, &pi); err == nil && pi.ID != "" {
			s.log.Warn("payment intent failed", "payment_intent", pi.ID)
		}
	}

	return &premiumpb.ActionResponse{
		Success: true,
		Message: fmt.Sprintf("handled %s", ev.Type),
	}, nil
}

func (s *PremiumService) GetPaymentHistory(ctx context.Context, req *premiumpb.GetPaymentHistoryRequest) (*premiumpb.GetPaymentHistoryResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	list, total, err := s.repo.ListPayments(ctx, req.UserId, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list payments")
	}

	items := make([]*premiumpb.PaymentItem, len(list))
	for i, p := range list {
		items[i] = &premiumpb.PaymentItem{
			Id:          p.ID,
			Plan:        p.Plan,
			AmountCents: p.AmountCents,
			Currency:    p.Currency,
			Status:      p.Status,
			CreatedAt:   p.CreatedAt.Format(time.RFC3339),
		}
	}
	return &premiumpb.GetPaymentHistoryResponse{
		Payments: items,
		Total:    total,
	}, nil
}

func (s *PremiumService) RunExpiryAndSync(ctx context.Context) error {
	expiredUserIDs, err := s.repo.ExpireSubscriptions(ctx)
	if err != nil {
		return err
	}
	if s.auth != nil {
		for _, uid := range expiredUserIDs {
			_, _ = s.auth.SetVerified(ctx, &authpb.SetVerifiedRequest{
				UserId:     uid,
				IsVerified: false,
			})
		}
	}

	activeUserIDs, err := s.repo.ListActiveVerifiedUserIDs(ctx)
	if err != nil {
		return err
	}
	if s.auth != nil {
		for _, uid := range activeUserIDs {
			_, _ = s.auth.SetVerified(ctx, &authpb.SetVerifiedRequest{
				UserId:     uid,
				IsVerified: true,
			})
		}
	}
	return nil
}
