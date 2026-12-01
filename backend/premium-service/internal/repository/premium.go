package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrAlreadyActiveOrPending = errors.New("verification request is already pending or approved")
	ErrNotFound               = errors.New("not found")
	ErrAlreadyReviewed        = errors.New("verification request already reviewed")
)

type VerificationModel struct {
	ID                  string
	UserID              string
	NationalIDEncrypted string
	Reason              string
	FacePhotoURL        string
	Status              string
	ReviewedBy          string
	ReviewedAt          *time.Time
	CreatedAt           time.Time
}

type SubscriptionModel struct {
	ID                    string
	UserID                string
	Plan                  string
	StripeSessionID       string
	StripePaymentIntentID string
	Status                string
	StartedAt             time.Time
	ExpiresAt             time.Time
	CreatedAt             time.Time
}

type PaymentModel struct {
	ID              string
	UserID          string
	SubscriptionID  string
	Plan            string
	AmountCents     int64
	Currency        string
	StripeSessionID string
	Status          string
	CreatedAt       time.Time
}

type PremiumRepository interface {
	CreateVerification(ctx context.Context, userID, nationalIDEnc, reason, facePhotoURL string) (*VerificationModel, error)
	GetLatestVerification(ctx context.Context, userID string) (*VerificationModel, error)
	ListVerifications(ctx context.Context, statusFilter string, limit, offset int) ([]*VerificationModel, int64, error)
	ReviewVerification(ctx context.Context, requestID, adminID, newStatus string) (*VerificationModel, error)

	GetActiveSubscription(ctx context.Context, userID string) (*SubscriptionModel, error)
	CreatePendingPayment(ctx context.Context, userID, plan string, amountCents int64, currency, sessionID string) error
	CompleteCheckout(ctx context.Context, sessionID, paymentIntentID string, duration time.Duration) (userID string, plan string, amountCents int64, currency string, expiresAt time.Time, alreadyProcessed bool, err error)
	MarkPaymentStatus(ctx context.Context, sessionID, status string) error
	ListPayments(ctx context.Context, userID string, limit, offset int) ([]*PaymentModel, int64, error)

	ExpireSubscriptions(ctx context.Context) (expiredUserIDs []string, err error)
	ListActiveVerifiedUserIDs(ctx context.Context) ([]string, error)
}

type pgPremiumRepo struct {
	pool *pgxpool.Pool
}

func NewPremiumRepository(pool *pgxpool.Pool) PremiumRepository {
	return &pgPremiumRepo{pool: pool}
}

func (r *pgPremiumRepo) CreateVerification(ctx context.Context, userID, nationalIDEnc, reason, facePhotoURL string) (*VerificationModel, error) {
	v := &VerificationModel{}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO verification_requests (user_id, national_id_encrypted, reason, face_photo_url, status)
		VALUES ($1::uuid, $2, $3, $4, 'pending')
		RETURNING id::text, user_id::text, national_id_encrypted, reason, face_photo_url, status, created_at
	`, userID, nationalIDEnc, reason, facePhotoURL).Scan(
		&v.ID, &v.UserID, &v.NationalIDEncrypted, &v.Reason, &v.FacePhotoURL, &v.Status, &v.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrAlreadyActiveOrPending
		}
		return nil, fmt.Errorf("create verification: %w", err)
	}
	return v, nil
}

func (r *pgPremiumRepo) GetLatestVerification(ctx context.Context, userID string) (*VerificationModel, error) {
	v := &VerificationModel{}
	var reviewedBy *string
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, reason, face_photo_url, status, reviewed_by::text, reviewed_at, created_at
		FROM verification_requests
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 1
	`, userID).Scan(
		&v.ID, &v.UserID, &v.Reason, &v.FacePhotoURL, &v.Status, &reviewedBy, &v.ReviewedAt, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if reviewedBy != nil {
		v.ReviewedBy = *reviewedBy
	}
	return v, nil
}

func (r *pgPremiumRepo) ListVerifications(ctx context.Context, statusFilter string, limit, offset int) ([]*VerificationModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	if statusFilter == "" {
		statusFilter = "pending"
	}

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM verification_requests WHERE status = $1`, statusFilter).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, user_id::text, reason, face_photo_url, status, reviewed_by::text, reviewed_at, created_at
		FROM verification_requests
		WHERE status = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, statusFilter, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []*VerificationModel
	for rows.Next() {
		v := &VerificationModel{}
		var reviewedBy *string
		if err := rows.Scan(&v.ID, &v.UserID, &v.Reason, &v.FacePhotoURL, &v.Status, &reviewedBy, &v.ReviewedAt, &v.CreatedAt); err != nil {
			return nil, 0, err
		}
		if reviewedBy != nil {
			v.ReviewedBy = *reviewedBy
		}
		list = append(list, v)
	}
	return list, total, nil
}

func (r *pgPremiumRepo) ReviewVerification(ctx context.Context, requestID, adminID, newStatus string) (*VerificationModel, error) {
	v := &VerificationModel{}
	var reviewedBy *string
	err := r.pool.QueryRow(ctx, `
		UPDATE verification_requests
		SET status = $1, reviewed_by = $2::uuid, reviewed_at = NOW()
		WHERE id = $3::uuid AND status = 'pending'
		RETURNING id::text, user_id::text, reason, face_photo_url, status, reviewed_by::text, reviewed_at, created_at
	`, newStatus, adminID, requestID).Scan(
		&v.ID, &v.UserID, &v.Reason, &v.FacePhotoURL, &v.Status, &reviewedBy, &v.ReviewedAt, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAlreadyReviewed
		}
		return nil, err
	}
	if reviewedBy != nil {
		v.ReviewedBy = *reviewedBy
	}
	return v, nil
}

func (r *pgPremiumRepo) GetActiveSubscription(ctx context.Context, userID string) (*SubscriptionModel, error) {
	s := &SubscriptionModel{}
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, plan, stripe_session_id, stripe_payment_intent_id, status, started_at, expires_at, created_at
		FROM subscriptions
		WHERE user_id = $1::uuid AND status = 'active' AND expires_at > NOW()
		ORDER BY expires_at DESC
		LIMIT 1
	`, userID).Scan(
		&s.ID, &s.UserID, &s.Plan, &s.StripeSessionID, &s.StripePaymentIntentID, &s.Status, &s.StartedAt, &s.ExpiresAt, &s.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return s, nil
}

func (r *pgPremiumRepo) CreatePendingPayment(ctx context.Context, userID, plan string, amountCents int64, currency, sessionID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payments (user_id, plan, amount_cents, currency, stripe_session_id, status)
		VALUES ($1::uuid, $2, $3, $4, $5, 'pending')
	`, userID, plan, amountCents, currency, sessionID)
	return err
}

func (r *pgPremiumRepo) CompleteCheckout(ctx context.Context, sessionID, paymentIntentID string, duration time.Duration) (string, string, int64, string, time.Time, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", "", 0, "", time.Time{}, false, err
	}
	defer tx.Rollback(ctx)

	var userID, plan, currency, payStatus string
	var amountCents int64
	err = tx.QueryRow(ctx, `
		SELECT user_id::text, plan, amount_cents, currency, status
		FROM payments
		WHERE stripe_session_id = $1
		FOR UPDATE
	`, sessionID).Scan(&userID, &plan, &amountCents, &currency, &payStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", 0, "", time.Time{}, false, ErrNotFound
		}
		return "", "", 0, "", time.Time{}, false, err
	}

	if payStatus == "succeeded" {
		var existingExp time.Time
		_ = tx.QueryRow(ctx, `SELECT expires_at FROM subscriptions WHERE stripe_session_id = $1`, sessionID).Scan(&existingExp)
		_ = tx.Commit(ctx)
		return userID, plan, amountCents, currency, existingExp, true, nil
	}

	baseTime := time.Now().UTC()
	var currentExpiry time.Time
	err = tx.QueryRow(ctx, `
		SELECT expires_at FROM subscriptions
		WHERE user_id = $1::uuid AND status = 'active' AND expires_at > NOW()
		ORDER BY expires_at DESC
		LIMIT 1
	`, userID).Scan(&currentExpiry)
	if err == nil && currentExpiry.After(baseTime) {
		baseTime = currentExpiry
	}
	newExpiry := baseTime.Add(duration)

	var subID string
	err = tx.QueryRow(ctx, `
		INSERT INTO subscriptions (user_id, plan, stripe_session_id, stripe_payment_intent_id, status, started_at, expires_at)
		VALUES ($1::uuid, $2, $3, $4, 'active', NOW(), $5)
		ON CONFLICT (stripe_session_id) DO UPDATE SET stripe_payment_intent_id = EXCLUDED.stripe_payment_intent_id
		RETURNING id::text
	`, userID, plan, sessionID, paymentIntentID, newExpiry).Scan(&subID)
	if err != nil {
		return "", "", 0, "", time.Time{}, false, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE payments
		SET status = 'succeeded', subscription_id = $1::uuid
		WHERE stripe_session_id = $2
	`, subID, sessionID); err != nil {
		return "", "", 0, "", time.Time{}, false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", "", 0, "", time.Time{}, false, err
	}

	return userID, plan, amountCents, currency, newExpiry, false, nil
}

func (r *pgPremiumRepo) MarkPaymentStatus(ctx context.Context, sessionID, newStatus string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE payments SET status = $1 WHERE stripe_session_id = $2 AND status = 'pending'
	`, newStatus, sessionID)
	return err
}

func (r *pgPremiumRepo) ListPayments(ctx context.Context, userID string, limit, offset int) ([]*PaymentModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM payments WHERE user_id = $1::uuid`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id::text, user_id::text, COALESCE(subscription_id::text, ''), plan, amount_cents, currency, stripe_session_id, status, created_at
		FROM payments
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []*PaymentModel
	for rows.Next() {
		p := &PaymentModel{}
		if err := rows.Scan(&p.ID, &p.UserID, &p.SubscriptionID, &p.Plan, &p.AmountCents, &p.Currency, &p.StripeSessionID, &p.Status, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, p)
	}
	return list, total, nil
}

func (r *pgPremiumRepo) ExpireSubscriptions(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		WITH expired AS (
			UPDATE subscriptions
			SET status = 'expired'
			WHERE status = 'active' AND expires_at <= NOW()
			RETURNING user_id
		)
		SELECT DISTINCT e.user_id::text
		FROM expired e
		WHERE NOT EXISTS (
			SELECT 1 FROM subscriptions s
			WHERE s.user_id = e.user_id AND s.status = 'active' AND s.expires_at > NOW()
		)
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var userIDs []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		userIDs = append(userIDs, uid)
	}
	return userIDs, nil
}

func (r *pgPremiumRepo) ListActiveVerifiedUserIDs(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT user_id::text
		FROM subscriptions
		WHERE status = 'active' AND expires_at > NOW()
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var userIDs []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		userIDs = append(userIDs, uid)
	}
	return userIDs, nil
}
