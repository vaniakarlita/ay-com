package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/community-service/communitypb"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CommunityService struct {
	communitypb.UnimplementedCommunityServiceServer
	repo     repository.CommunityRepository
	rdb      *redis.Client
	notifier *notifier.Publisher
	logger   *slog.Logger
}

func NewCommunityService(repo repository.CommunityRepository, rdb *redis.Client, pub *notifier.Publisher, logger *slog.Logger) *CommunityService {
	return &CommunityService{
		repo:     repo,
		rdb:      rdb,
		notifier: pub,
		logger:   logger,
	}
}

func toProtoCommunity(m *repository.CommunityModel) *communitypb.Community {
	if m == nil {
		return nil
	}
	return &communitypb.Community{
		Id:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		IconUrl:     m.IconURL,
		BannerUrl:   m.BannerURL,
		Rules:       m.Rules,
		Categories:  m.Categories,
		CreatorId:   m.CreatorID,
		Status:      m.Status,
		MemberCount: m.MemberCount,
		CreatedAt:   m.CreatedAt.Format(time.RFC3339),
		MyRole:      m.MyRole,
		MyStatus:    m.MyStatus,
	}
}

func (s *CommunityService) CreateCommunity(ctx context.Context, req *communitypb.CreateCommunityRequest) (*communitypb.CommunityResponse, error) {
	if req.CreatorId == "" || req.Name == "" || req.Description == "" {
		return nil, status.Error(codes.InvalidArgument, "creator_id, name, and description are required")
	}

	model := &repository.CommunityModel{
		Name:        req.Name,
		Description: req.Description,
		IconURL:     req.IconUrl,
		BannerURL:   req.BannerUrl,
		Rules:       req.Rules,
		CreatorID:   req.CreatorId,
	}

	if err := s.repo.CreateCommunity(ctx, model, req.Categories); err != nil {
		s.logger.Error("create community failed", "error", err)
		return nil, status.Errorf(codes.Internal, "create community: %v", err)
	}

	return &communitypb.CommunityResponse{
		Success:   true,
		Message:   "Community created and pending admin approval",
		Community: toProtoCommunity(model),
	}, nil
}

func (s *CommunityService) GetCommunity(ctx context.Context, req *communitypb.GetCommunityRequest) (*communitypb.CommunityResponse, error) {
	if req.CommunityId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id is required")
	}

	model, err := s.repo.GetCommunity(ctx, req.CommunityId, req.ViewerUserId)
	if err != nil {
		s.logger.Error("get community failed", "error", err)
		return nil, status.Errorf(codes.Internal, "get community: %v", err)
	}
	if model == nil {
		return nil, status.Error(codes.NotFound, "community not found")
	}

	return &communitypb.CommunityResponse{
		Success:   true,
		Community: toProtoCommunity(model),
	}, nil
}

func (s *CommunityService) ListCommunities(ctx context.Context, req *communitypb.ListCommunitiesRequest) (*communitypb.ListCommunitiesResponse, error) {
	list, total, err := s.repo.ListCommunities(ctx, req.ViewerUserId, req.Filter, req.Query, req.Category, int(req.Limit), int(req.Offset))
	if err != nil {
		s.logger.Error("list communities failed", "error", err)
		return nil, status.Errorf(codes.Internal, "list communities: %v", err)
	}

	protoList := make([]*communitypb.Community, len(list))
	for i, c := range list {
		protoList[i] = toProtoCommunity(&c)
	}

	return &communitypb.ListCommunitiesResponse{
		Communities: protoList,
		Total:       total,
	}, nil
}

func (s *CommunityService) RequestJoin(ctx context.Context, req *communitypb.JoinActionRequest) (*communitypb.JoinActionResponse, error) {
	if req.CommunityId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id and user_id are required")
	}

	if err := s.repo.RequestJoin(ctx, req.CommunityId, req.UserId); err != nil {
		s.logger.Error("request join failed", "error", err)
		return nil, status.Errorf(codes.Internal, "request join: %v", err)
	}

	return &communitypb.JoinActionResponse{
		Success: true,
		Message: "Join request submitted",
	}, nil
}

func (s *CommunityService) ReviewJoinRequest(ctx context.Context, req *communitypb.ReviewJoinActionRequest) (*communitypb.JoinActionResponse, error) {
	if req.CommunityId == "" || req.ReviewerId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id, reviewer_id, and target_user_id are required")
	}

	if err := s.repo.ReviewJoinRequest(ctx, req.CommunityId, req.ReviewerId, req.TargetUserId, req.Action); err != nil {
		s.logger.Error("review join request failed", "error", err)
		return nil, status.Errorf(codes.PermissionDenied, "review join request: %v", err)
	}

	if s.rdb != nil {
		s.rdb.Del(ctx, fmt.Sprintf("comm_memberships:%s", req.TargetUserId))
	}

	if s.notifier != nil && req.Action == "approve" {
		s.notifier.PublishNotification(ctx, notifier.Event{
			Type:    "community",
			UserID:  req.TargetUserId,
			ActorID: req.ReviewerId,
		})
	}

	return &communitypb.JoinActionResponse{
		Success: true,
		Message: fmt.Sprintf("Request %sd", req.Action),
	}, nil
}

func (s *CommunityService) ListMembers(ctx context.Context, req *communitypb.ListMembersRequest) (*communitypb.ListMembersResponse, error) {
	if req.CommunityId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id is required")
	}

	members, total, err := s.repo.ListMembers(ctx, req.CommunityId, req.ViewerUserId, req.RoleFilter, req.Query, int(req.Limit), int(req.Offset))
	if err != nil {
		s.logger.Error("list members failed", "error", err)
		return nil, status.Errorf(codes.Internal, "list members: %v", err)
	}

	protoMembers := make([]*communitypb.MemberItem, len(members))
	for i, m := range members {
		protoMembers[i] = &communitypb.MemberItem{
			UserId:   m.UserID,
			Role:     m.Role,
			Status:   m.Status,
			JoinedAt: m.JoinedAt.Format(time.RFC3339),
		}
	}

	return &communitypb.ListMembersResponse{
		Members: protoMembers,
		Total:   total,
	}, nil
}

func (s *CommunityService) UpdateMemberRole(ctx context.Context, req *communitypb.UpdateMemberRoleRequest) (*communitypb.JoinActionResponse, error) {
	if req.CommunityId == "" || req.OwnerId == "" || req.TargetUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id, owner_id, and target_user_id are required")
	}

	if err := s.repo.UpdateMemberRole(ctx, req.CommunityId, req.OwnerId, req.TargetUserId, req.NewRole); err != nil {
		s.logger.Error("update member role failed", "error", err)
		return nil, status.Errorf(codes.PermissionDenied, "update role: %v", err)
	}

	return &communitypb.JoinActionResponse{
		Success: true,
		Message: fmt.Sprintf("Role updated to %s", req.NewRole),
	}, nil
}

func (s *CommunityService) CheckMembership(ctx context.Context, req *communitypb.CheckMembershipRequest) (*communitypb.CheckMembershipResponse, error) {
	isMember, role, st, err := s.repo.CheckMembership(ctx, req.CommunityId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "check membership: %v", err)
	}
	return &communitypb.CheckMembershipResponse{
		IsMember: isMember,
		Role:     role,
		Status:   st,
	}, nil
}

func (s *CommunityService) CheckMembershipsBatch(ctx context.Context, req *communitypb.CheckMembershipsBatchRequest) (*communitypb.CheckMembershipsBatchResponse, error) {
	joined, err := s.repo.CheckMembershipsBatch(ctx, req.UserId, req.CommunityIds)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "batch check: %v", err)
	}
	return &communitypb.CheckMembershipsBatchResponse{
		JoinedCommunityIds: joined,
	}, nil
}

func (s *CommunityService) AdminReviewCommunity(ctx context.Context, req *communitypb.AdminReviewCommunityRequest) (*communitypb.CommunityResponse, error) {
	if req.CommunityId == "" {
		return nil, status.Error(codes.InvalidArgument, "community_id is required")
	}

	model, err := s.repo.AdminReviewCommunity(ctx, req.CommunityId, req.Action)
	if err != nil {
		s.logger.Error("admin review community failed", "error", err)
		return nil, status.Errorf(codes.Internal, "review community: %v", err)
	}

	if s.rdb != nil && model != nil {
		s.rdb.Del(ctx, fmt.Sprintf("comm_memberships:%s", model.CreatorID))
	}

	return &communitypb.CommunityResponse{
		Success:   true,
		Message:   fmt.Sprintf("Community %sd", req.Action),
		Community: toProtoCommunity(model),
	}, nil
}

func (s *CommunityService) ListCommunityCategories(ctx context.Context, req *communitypb.Empty) (*communitypb.ListCategoriesResponse, error) {
	cats, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list categories: %v", err)
	}
	protoCats := make([]*communitypb.CommunityCategory, len(cats))
	for i, c := range cats {
		protoCats[i] = &communitypb.CommunityCategory{Id: c.ID, Name: c.Name}
	}
	return &communitypb.ListCategoriesResponse{Categories: protoCats}, nil
}

func (s *CommunityService) CreateCommunityCategory(ctx context.Context, req *communitypb.CategoryActionRequest) (*communitypb.CategoryResponse, error) {
	cat, err := s.repo.CreateCategory(ctx, req.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "create category: %v", err)
	}
	return &communitypb.CategoryResponse{
		Success:  true,
		Category: &communitypb.CommunityCategory{Id: cat.ID, Name: cat.Name},
	}, nil
}

func (s *CommunityService) UpdateCommunityCategory(ctx context.Context, req *communitypb.UpdateCategoryRequest) (*communitypb.CategoryResponse, error) {
	cat, err := s.repo.UpdateCategory(ctx, req.Id, req.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "update category: %v", err)
	}
	return &communitypb.CategoryResponse{
		Success:  true,
		Category: &communitypb.CommunityCategory{Id: cat.ID, Name: cat.Name},
	}, nil
}

func (s *CommunityService) DeleteCommunityCategory(ctx context.Context, req *communitypb.DeleteCategoryRequest) (*communitypb.CategoryResponse, error) {
	if err := s.repo.DeleteCategory(ctx, req.Id); err != nil {
		return nil, status.Errorf(codes.Internal, "delete category: %v", err)
	}
	return &communitypb.CategoryResponse{Success: true}, nil
}
