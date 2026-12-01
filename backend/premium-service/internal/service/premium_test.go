package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vaniakarlita/ay-com/backend/premium-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/crypto"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/premium-service/premiumpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type mockAuthClient struct {
	verified map[string]bool
	failNext bool
}

func (m *mockAuthClient) SetVerified(ctx context.Context, in *authpb.SetVerifiedRequest, opts ...grpc.CallOption) (*authpb.AdminUserActionResponse, error) {
	if m.failNext {
		m.failNext = false
		return nil, status.Error(codes.Unavailable, "auth down")
	}
	m.verified[in.UserId] = in.IsVerified
	return &authpb.AdminUserActionResponse{Success: true}, nil
}

func (m *mockAuthClient) AdminListUsers(ctx context.Context, in *authpb.AdminListUsersRequest, opts ...grpc.CallOption) (*authpb.AdminListUsersResponse, error) {
	return &authpb.AdminListUsersResponse{}, nil
}

type mockCheckoutCreator struct{}

func (m *mockCheckoutCreator) CreateSession(plan, userID, successURL, cancelURL string, amountCents int64, priceID string) (string, string, error) {
	return "cs_test_123", "https://checkout.stripe.com/pay/cs_test_123", nil
}

type mockPremiumRepo struct {
	verifs       map[string][]*repository.VerificationModel
	subs         map[string]*repository.SubscriptionModel
	subsBySess   map[string]*repository.SubscriptionModel
	payments     map[string]*repository.PaymentModel
	nowFn        func() time.Time
	seq          int
}

func newMockPremiumRepo() *mockPremiumRepo {
	return &mockPremiumRepo{
		verifs:     make(map[string][]*repository.VerificationModel),
		subs:       make(map[string]*repository.SubscriptionModel),
		subsBySess: make(map[string]*repository.SubscriptionModel),
		payments:   make(map[string]*repository.PaymentModel),
		nowFn:      time.Now,
	}
}

func (m *mockPremiumRepo) CreateVerification(ctx context.Context, userID, nationalIDEnc, reason, facePhotoURL string) (*repository.VerificationModel, error) {
	for _, existing := range m.verifs[userID] {
		if existing.Status == "pending" || existing.Status == "approved" {
			return nil, repository.ErrAlreadyActiveOrPending
		}
	}
	m.seq++
	v := &repository.VerificationModel{
		ID:                  fmt.Sprintf("vr-%d", m.seq),
		UserID:              userID,
		NationalIDEncrypted: nationalIDEnc,
		Reason:              reason,
		FacePhotoURL:        facePhotoURL,
		Status:              "pending",
		CreatedAt:           m.nowFn(),
	}
	m.verifs[userID] = append(m.verifs[userID], v)
	return v, nil
}

func (m *mockPremiumRepo) GetLatestVerification(ctx context.Context, userID string) (*repository.VerificationModel, error) {
	list := m.verifs[userID]
	if len(list) == 0 {
		return nil, nil
	}
	return list[len(list)-1], nil
}

func (m *mockPremiumRepo) ListVerifications(ctx context.Context, statusFilter string, limit, offset int) ([]*repository.VerificationModel, int64, error) {
	var out []*repository.VerificationModel
	for _, list := range m.verifs {
		for _, v := range list {
			if statusFilter == "" || v.Status == statusFilter {
				out = append(out, v)
			}
		}
	}
	return out, int64(len(out)), nil
}

func (m *mockPremiumRepo) ReviewVerification(ctx context.Context, requestID, adminID, newStatus string) (*repository.VerificationModel, error) {
	for _, list := range m.verifs {
		for _, v := range list {
			if v.ID == requestID {
				if v.Status != "pending" {
					return nil, repository.ErrAlreadyReviewed
				}
				v.Status = newStatus
				v.ReviewedBy = adminID
				now := m.nowFn()
				v.ReviewedAt = &now
				return v, nil
			}
		}
	}
	return nil, repository.ErrAlreadyReviewed
}

func (m *mockPremiumRepo) GetActiveSubscription(ctx context.Context, userID string) (*repository.SubscriptionModel, error) {
	s, ok := m.subs[userID]
	if !ok || s.Status != "active" || !s.ExpiresAt.After(m.nowFn()) {
		return nil, nil
	}
	return s, nil
}

func (m *mockPremiumRepo) CreatePendingPayment(ctx context.Context, userID, plan string, amountCents int64, currency, sessionID string) error {
	m.seq++
	m.payments[sessionID] = &repository.PaymentModel{
		ID:              fmt.Sprintf("pay-%d", m.seq),
		UserID:          userID,
		Plan:            plan,
		AmountCents:     amountCents,
		Currency:        currency,
		StripeSessionID: sessionID,
		Status:          "pending",
		CreatedAt:       m.nowFn(),
	}
	return nil
}

func (m *mockPremiumRepo) CompleteCheckout(ctx context.Context, sessionID, paymentIntentID string, duration time.Duration) (string, string, int64, string, time.Time, bool, error) {
	pay, ok := m.payments[sessionID]
	if !ok {
		return "", "", 0, "", time.Time{}, false, repository.ErrNotFound
	}
	if pay.Status == "succeeded" {
		sub := m.subsBySess[sessionID]
		return pay.UserID, pay.Plan, pay.AmountCents, pay.Currency, sub.ExpiresAt, true, nil
	}

	base := m.nowFn().UTC()
	if existing, ok := m.subs[pay.UserID]; ok && existing.Status == "active" && existing.ExpiresAt.After(base) {
		base = existing.ExpiresAt
	}
	exp := base.Add(duration)
	m.seq++
	sub := &repository.SubscriptionModel{
		ID:                    fmt.Sprintf("sub-%d", m.seq),
		UserID:                pay.UserID,
		Plan:                  pay.Plan,
		StripeSessionID:       sessionID,
		StripePaymentIntentID: paymentIntentID,
		Status:                "active",
		StartedAt:             m.nowFn(),
		ExpiresAt:             exp,
		CreatedAt:             m.nowFn(),
	}
	m.subs[pay.UserID] = sub
	m.subsBySess[sessionID] = sub
	pay.Status = "succeeded"
	pay.SubscriptionID = sub.ID
	return pay.UserID, pay.Plan, pay.AmountCents, pay.Currency, exp, false, nil
}

func (m *mockPremiumRepo) MarkPaymentStatus(ctx context.Context, sessionID, status string) error {
	if p, ok := m.payments[sessionID]; ok {
		p.Status = status
	}
	return nil
}

func (m *mockPremiumRepo) ListPayments(ctx context.Context, userID string, limit, offset int) ([]*repository.PaymentModel, int64, error) {
	var out []*repository.PaymentModel
	for _, p := range m.payments {
		if p.UserID == userID {
			out = append(out, p)
		}
	}
	return out, int64(len(out)), nil
}

func (m *mockPremiumRepo) ExpireSubscriptions(ctx context.Context) ([]string, error) {
	var expired []string
	for uid, s := range m.subs {
		if s.Status == "active" && !s.ExpiresAt.After(m.nowFn()) {
			s.Status = "expired"
			expired = append(expired, uid)
		}
	}
	return expired, nil
}

func (m *mockPremiumRepo) ListActiveVerifiedUserIDs(ctx context.Context) ([]string, error) {
	var active []string
	for uid, s := range m.subs {
		if s.Status == "active" && s.ExpiresAt.After(m.nowFn()) {
			active = append(active, uid)
		}
	}
	return active, nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func signStripePayload(payload []byte, secret string) string {
	ts := time.Now().Unix()
	signed := fmt.Sprintf("%d.%s", ts, string(payload))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signed))
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%d,v1=%s", ts, sig)
}

func TestConfigValidation_ForbidsEmptyAndLiveKey(t *testing.T) {
	cfg := &config.Config{
		EncryptionKey:       "k",
		StripeSecretKey:     "sk_live_123",
		StripeWebhookSecret: "whsec_123",
	}
	require.Error(t, cfg.Validate())

	cfg.StripeSecretKey = "sk_test_123"
	require.NoError(t, cfg.Validate())
}

func TestVerification_EncryptionRejectedReapplyAndAdminNoNIK(t *testing.T) {
	repo := newMockPremiumRepo()
	auth := &mockAuthClient{verified: map[string]bool{}}
	key := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	svc := NewPremiumService(repo, auth, &mockCheckoutCreator{}, nil, key, "whsec_test", "https://proj.supabase.co", "media", "", "", testLogger())

	subRes, err := svc.SubmitVerification(context.Background(), &premiumpb.SubmitVerificationRequest{
		UserId:       "u1",
		NationalId:   "3174012345678901",
		Reason:       "Content creator",
		FacePhotoUrl: "https://proj.supabase.co/storage/v1/object/public/media/profile/face.jpg",
	})
	require.NoError(t, err)
	require.True(t, subRes.Success)

	dec, err := crypto.Decrypt(repo.verifs["u1"][0].NationalIDEncrypted, key)
	require.NoError(t, err)
	require.Equal(t, "3174012345678901", dec)

	adminList, err := svc.ListVerificationRequests(context.Background(), &premiumpb.ListVerificationRequestsRequest{Status: "pending"})
	require.NoError(t, err)
	require.Len(t, adminList.Requests, 1)
	rawJSON, _ := json.Marshal(adminList.Requests[0])
	require.NotContains(t, string(rawJSON), "3174012345678901")

	_, err = svc.CreateCheckoutSession(context.Background(), &premiumpb.CreateCheckoutSessionRequest{
		UserId: "u1",
		Plan:   "monthly",
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	_, err = svc.ReviewVerificationRequest(context.Background(), &premiumpb.ReviewVerificationRequestMsg{
		RequestId: subRes.Request.Id,
		AdminId:   "admin-1",
		Action:    "reject",
	})
	require.NoError(t, err)

	res2, err := svc.SubmitVerification(context.Background(), &premiumpb.SubmitVerificationRequest{
		UserId:       "u1",
		NationalId:   "3174012345678901",
		Reason:       "Reapply with clearer photo",
		FacePhotoUrl: "https://proj.supabase.co/storage/v1/object/public/media/profile/face2.jpg",
	})
	require.NoError(t, err)
	require.Equal(t, "pending", res2.Request.Status)
}

func TestWebhook_InvalidSigIdempotencyRenewalAndExpiry(t *testing.T) {
	repo := newMockPremiumRepo()
	now := time.Now().UTC()
	repo.nowFn = func() time.Time { return now }
	auth := &mockAuthClient{verified: map[string]bool{}}
	whSecret := "whsec_test_secret_123"
	svc := NewPremiumService(repo, auth, &mockCheckoutCreator{}, nil, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", whSecret, "", "", "", "", testLogger())

	vr, err := svc.SubmitVerification(context.Background(), &premiumpb.SubmitVerificationRequest{
		UserId:       "u1",
		NationalId:   "3174012345678901",
		Reason:       "Creator",
		FacePhotoUrl: "https://example.com/face.jpg",
	})
	require.NoError(t, err)
	_, err = svc.ReviewVerificationRequest(context.Background(), &premiumpb.ReviewVerificationRequestMsg{
		RequestId: vr.Request.Id,
		AdminId:   "admin-1",
		Action:    "approve",
	})
	require.NoError(t, err)

	csRes, err := svc.CreateCheckoutSession(context.Background(), &premiumpb.CreateCheckoutSessionRequest{
		UserId: "u1",
		Plan:   "monthly",
	})
	require.NoError(t, err)
	require.Equal(t, "cs_test_123", csRes.SessionId)

	payload := []byte(`{"id":"evt_1","api_version":"2024-12-18.acacia","type":"checkout.session.completed","data":{"object":{"id":"cs_test_123","metadata":{"plan":"monthly","user_id":"u1"}}}}`)
	_, err = svc.HandleStripeWebhook(context.Background(), &premiumpb.HandleStripeWebhookRequest{
		Payload:   payload,
		Signature: "t=123,v1=bad_sig",
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	sig := signStripePayload(payload, whSecret)
	_, err = svc.HandleStripeWebhook(context.Background(), &premiumpb.HandleStripeWebhookRequest{
		Payload:   payload,
		Signature: sig,
	})
	require.NoError(t, err)
	require.True(t, auth.verified["u1"])
	firstExpiry := repo.subs["u1"].ExpiresAt

	_, err = svc.HandleStripeWebhook(context.Background(), &premiumpb.HandleStripeWebhookRequest{
		Payload:   payload,
		Signature: sig,
	})
	require.NoError(t, err)
	require.Equal(t, firstExpiry, repo.subs["u1"].ExpiresAt)

	require.NoError(t, repo.CreatePendingPayment(context.Background(), "u1", "monthly", 499, "usd", "cs_test_renew"))
	renewPayload := []byte(`{"id":"evt_2","api_version":"2024-12-18.acacia","type":"checkout.session.completed","data":{"object":{"id":"cs_test_renew","metadata":{"plan":"monthly","user_id":"u1"}}}}`)
	_, err = svc.HandleStripeWebhook(context.Background(), &premiumpb.HandleStripeWebhookRequest{
		Payload:   renewPayload,
		Signature: signStripePayload(renewPayload, whSecret),
	})
	require.NoError(t, err)
	expectedRenewExpiry := firstExpiry.Add(30 * 24 * time.Hour)
	require.Equal(t, expectedRenewExpiry, repo.subs["u1"].ExpiresAt)

	now = expectedRenewExpiry.Add(1 * time.Minute)
	require.NoError(t, svc.RunExpiryAndSync(context.Background()))
	require.False(t, auth.verified["u1"])
}
