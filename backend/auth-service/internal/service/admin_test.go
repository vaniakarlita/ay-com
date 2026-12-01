package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/vaniakarlita/ay-com/backend/auth-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/auth-service/internal/repository"
)

func TestAdminBanUser_Success(t *testing.T) {
	f := newFixture()

	adminProf := repository.Profile{
		ID:      "admin-1",
		IsAdmin: true,
	}
	targetProf := repository.Profile{
		ID:      "user-1",
		IsAdmin: false,
	}

	f.users.On("FindProfile", mock.Anything, "admin-1").Return(adminProf, nil)
	f.users.On("FindProfile", mock.Anything, "user-1").Return(targetProf, nil)
	f.users.On("AdminSetBan", mock.Anything, "user-1", true).Return(nil)
	f.tokens.On("RevokeAllUserTokens", mock.Anything, "user-1").Return(nil)

	res, err := f.svc.AdminBanUser(context.Background(), &authpb.AdminBanUserRequest{
		AdminId:      "admin-1",
		TargetUserId: "user-1",
	})

	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.True(t, res.Success)
}

func TestAdminBanUser_CannotBanSelf(t *testing.T) {
	f := newFixture()

	_, err := f.svc.AdminBanUser(context.Background(), &authpb.AdminBanUserRequest{
		AdminId:      "admin-1",
		TargetUserId: "admin-1",
	})

	assert.Error(t, err)
}

func TestAdminBanUser_CannotBanOtherAdmin(t *testing.T) {
	f := newFixture()

	adminProf := repository.Profile{
		ID:      "admin-1",
		IsAdmin: true,
	}
	targetAdminProf := repository.Profile{
		ID:      "admin-2",
		IsAdmin: true,
	}

	f.users.On("FindProfile", mock.Anything, "admin-1").Return(adminProf, nil)
	f.users.On("FindProfile", mock.Anything, "admin-2").Return(targetAdminProf, nil)

	_, err := f.svc.AdminBanUser(context.Background(), &authpb.AdminBanUserRequest{
		AdminId:      "admin-1",
		TargetUserId: "admin-2",
	})

	assert.Error(t, err)
}

func TestAdminListUsers_Success(t *testing.T) {
	f := newFixture()

	mockUsers := []repository.AdminUserModel{
		{
			ID:        "u1",
			Name:      "User One",
			Username:  "user1",
			Email:     "user1@example.com",
			IsActive:  true,
			CreatedAt: time.Now(),
		},
	}

	f.users.On("AdminListUsers", mock.Anything, "user", 10, 0).Return(mockUsers, int64(1), nil)

	res, err := f.svc.AdminListUsers(context.Background(), &authpb.AdminListUsersRequest{
		Query:  "user",
		Limit:  10,
		Offset: 0,
	})

	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.Equal(t, int64(1), res.Total)
	assert.Len(t, res.Users, 1)
	assert.Equal(t, "user1", res.Users[0].Username)
}
