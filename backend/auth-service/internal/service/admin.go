package service

import (
	"context"

	"github.com/vaniakarlita/ay-com/backend/auth-service/authpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *AuthService) AdminListUsers(ctx context.Context, req *authpb.AdminListUsersRequest) (*authpb.AdminListUsersResponse, error) {
	users, total, err := s.users.AdminListUsers(ctx, req.Query, int(req.Limit), int(req.Offset))
	if err != nil {
		s.log.Error("admin list users failed", "error", err)
		return nil, status.Error(codes.Internal, "failed to list users")
	}

	items := make([]*authpb.AdminUserItem, len(users))
	for i, u := range users {
		items[i] = &authpb.AdminUserItem{
			UserId:            u.ID,
			Name:              u.Name,
			Username:          u.Username,
			Email:             u.Email,
			ProfilePictureUrl: u.ProfilePictureURL,
			IsActive:          u.IsActive,
			IsBanned:          u.IsBanned,
			IsDeactivated:     u.IsDeactivated,
			IsAdmin:           u.IsAdmin,
			IsVerified:        u.IsVerified,
			Newsletter:        u.Newsletter,
			CreatedAt:         u.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	return &authpb.AdminListUsersResponse{
		Users: items,
		Total: total,
	}, nil
}

func (s *AuthService) AdminBanUser(ctx context.Context, req *authpb.AdminBanUserRequest) (*authpb.AdminUserActionResponse, error) {
	if req.AdminId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "admin_id and target_user_id are required")
	}
	if req.AdminId == req.TargetUserId {
		return nil, status.Error(codes.InvalidArgument, "cannot ban yourself")
	}

	adminProf, err := s.users.FindProfile(ctx, req.AdminId)
	if err != nil || !adminProf.IsAdmin {
		return nil, status.Error(codes.PermissionDenied, "unauthorized admin access")
	}

	targetProf, err := s.users.FindProfile(ctx, req.TargetUserId)
	if err != nil {
		return nil, status.Error(codes.NotFound, "target user not found")
	}
	if targetProf.IsAdmin {
		return nil, status.Error(codes.PermissionDenied, "cannot ban another admin")
	}

	if err := s.users.AdminSetBan(ctx, req.TargetUserId, true); err != nil {
		s.log.Error("admin ban user failed", "error", err, "target_user_id", req.TargetUserId)
		return nil, status.Error(codes.Internal, "failed to ban user")
	}

	_ = s.tokens.RevokeAllUserTokens(ctx, req.TargetUserId)

	return &authpb.AdminUserActionResponse{
		Success: true,
		Message: "User has been banned and sessions revoked",
	}, nil
}

func (s *AuthService) AdminUnbanUser(ctx context.Context, req *authpb.AdminBanUserRequest) (*authpb.AdminUserActionResponse, error) {
	if req.AdminId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "admin_id and target_user_id are required")
	}

	adminProf, err := s.users.FindProfile(ctx, req.AdminId)
	if err != nil || !adminProf.IsAdmin {
		return nil, status.Error(codes.PermissionDenied, "unauthorized admin access")
	}

	if err := s.users.AdminSetBan(ctx, req.TargetUserId, false); err != nil {
		s.log.Error("admin unban user failed", "error", err, "target_user_id", req.TargetUserId)
		return nil, status.Error(codes.Internal, "failed to unban user")
	}

	return &authpb.AdminUserActionResponse{
		Success: true,
		Message: "User has been unbanned",
	}, nil
}

func (s *AuthService) SetVerified(ctx context.Context, req *authpb.SetVerifiedRequest) (*authpb.AdminUserActionResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	if err := s.users.SetVerified(ctx, req.UserId, req.IsVerified); err != nil {
		s.log.Error("set verified failed", "error", err, "user_id", req.UserId)
		return nil, status.Error(codes.Internal, "failed to update verified status")
	}

	return &authpb.AdminUserActionResponse{
		Success: true,
		Message: "Verified status updated",
	}, nil
}
