package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"google.golang.org/grpc"
)

type mockAuthClient struct {
	authpb.AuthServiceClient
	getProfileFunc func(ctx context.Context, req *authpb.GetProfileRequest) (*authpb.GetProfileResponse, error)
}

func (m *mockAuthClient) GetProfile(ctx context.Context, req *authpb.GetProfileRequest, opts ...grpc.CallOption) (*authpb.GetProfileResponse, error) {
	if m.getProfileFunc != nil {
		return m.getProfileFunc(ctx, req)
	}
	return nil, errors.New("not implemented")
}

func generateTestToken(secret, userID string) string {
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    "ay-auth",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
	})
	s, _ := tok.SignedString([]byte(secret))
	return s
}

func TestRequireAdmin_Success(t *testing.T) {
	secret := "secret-key"
	client := &mockAuthClient{
		getProfileFunc: func(ctx context.Context, req *authpb.GetProfileRequest) (*authpb.GetProfileResponse, error) {
			return &authpb.GetProfileResponse{
				UserId:  req.UserId,
				IsAdmin: true,
			}, nil
		},
	}

	handler := middleware.RequireAdmin(client, secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestToken(secret, "admin-user"))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestRequireAdmin_ForbiddenIfNotAdmin(t *testing.T) {
	secret := "secret-key"
	client := &mockAuthClient{
		getProfileFunc: func(ctx context.Context, req *authpb.GetProfileRequest) (*authpb.GetProfileResponse, error) {
			return &authpb.GetProfileResponse{
				UserId:  req.UserId,
				IsAdmin: false,
			}, nil
		},
	}

	handler := middleware.RequireAdmin(client, secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+generateTestToken(secret, "regular-user"))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestRequireAdmin_UnauthorizedIfNoToken(t *testing.T) {
	secret := "secret-key"
	client := &mockAuthClient{}

	handler := middleware.RequireAdmin(client, secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/admin/users", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}
