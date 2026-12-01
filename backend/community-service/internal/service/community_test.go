package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/vaniakarlita/ay-com/backend/community-service/communitypb"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/service"
)

type mockRepo struct {
	communities map[string]*repository.CommunityModel
	categories  []repository.CategoryModel
	roles       map[string]string
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		communities: make(map[string]*repository.CommunityModel),
		roles:       make(map[string]string),
	}
}

func (m *mockRepo) CreateCommunity(ctx context.Context, c *repository.CommunityModel, categoryNames []string) error {
	c.ID = "comm-1"
	c.Status = "pending"
	c.CreatedAt = time.Now()
	c.Categories = categoryNames
	m.communities[c.ID] = c
	return nil
}

func (m *mockRepo) GetCommunity(ctx context.Context, communityID, viewerID string) (*repository.CommunityModel, error) {
	return m.communities[communityID], nil
}

func (m *mockRepo) ListCommunities(ctx context.Context, viewerID, filter, query, category string, limit, offset int) ([]repository.CommunityModel, int64, error) {
	var list []repository.CommunityModel
	for _, c := range m.communities {
		list = append(list, *c)
	}
	return list, int64(len(list)), nil
}

func (m *mockRepo) RequestJoin(ctx context.Context, communityID, userID string) error {
	m.roles[communityID+":"+userID] = "pending"
	return nil
}

func (m *mockRepo) ReviewJoinRequest(ctx context.Context, communityID, reviewerID, targetUserID, action string) error {
	if action == "approve" {
		m.roles[communityID+":"+targetUserID] = "member"
	} else {
		delete(m.roles, communityID+":"+targetUserID)
	}
	return nil
}

func (m *mockRepo) ListMembers(ctx context.Context, communityID, viewerID, roleFilter, query string, limit, offset int) ([]repository.MemberModel, int64, error) {
	return []repository.MemberModel{
		{UserID: "u-owner", Role: "owner", Status: "approved", JoinedAt: time.Now()},
	}, 1, nil
}

func (m *mockRepo) UpdateMemberRole(ctx context.Context, communityID, ownerID, targetUserID, newRole string) error {
	m.roles[communityID+":"+targetUserID] = newRole
	return nil
}

func (m *mockRepo) CheckMembership(ctx context.Context, communityID, userID string) (bool, string, string, error) {
	role := m.roles[communityID+":"+userID]
	if role == "owner" || role == "moderator" || role == "member" {
		return true, role, "approved", nil
	}
	return false, "", role, nil
}

func (m *mockRepo) CheckMembershipsBatch(ctx context.Context, userID string, communityIDs []string) ([]string, error) {
	return []string{"comm-1"}, nil
}

func (m *mockRepo) AdminReviewCommunity(ctx context.Context, communityID, action string) (*repository.CommunityModel, error) {
	c := m.communities[communityID]
	if c != nil {
		if action == "approve" {
			c.Status = "approved"
			c.MemberCount = 1
			m.roles[communityID+":"+c.CreatorID] = "owner"
		} else {
			c.Status = "rejected"
		}
	}
	return c, nil
}

func (m *mockRepo) ListCategories(ctx context.Context) ([]repository.CategoryModel, error) {
	return m.categories, nil
}

func (m *mockRepo) CreateCategory(ctx context.Context, name string) (*repository.CategoryModel, error) {
	cat := repository.CategoryModel{ID: "cat-1", Name: name}
	m.categories = append(m.categories, cat)
	return &cat, nil
}

func (m *mockRepo) UpdateCategory(ctx context.Context, id, name string) (*repository.CategoryModel, error) {
	cat := repository.CategoryModel{ID: id, Name: name}
	return &cat, nil
}

func (m *mockRepo) DeleteCategory(ctx context.Context, id string) error {
	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestCommunityFlow(t *testing.T) {
	repo := newMockRepo()
	svc := service.NewCommunityService(repo, nil, nil, testLogger())

	// 1. Create Community
	createRes, err := svc.CreateCommunity(context.Background(), &communitypb.CreateCommunityRequest{
		CreatorId:   "creator-1",
		Name:        "Gaming Club",
		Description: "All about games",
		Rules:       []string{"Be polite"},
		Categories:  []string{"Gaming"},
	})
	assert.NoError(t, err)
	assert.True(t, createRes.Success)
	assert.Equal(t, "pending", createRes.Community.Status)

	// 2. Admin Review Approve
	revRes, err := svc.AdminReviewCommunity(context.Background(), &communitypb.AdminReviewCommunityRequest{
		CommunityId: "comm-1",
		Action:      "approve",
	})
	assert.NoError(t, err)
	assert.True(t, revRes.Success)
	assert.Equal(t, "approved", revRes.Community.Status)
	assert.Equal(t, int32(1), revRes.Community.MemberCount)

	// 3. Check Owner Membership
	checkRes, err := svc.CheckMembership(context.Background(), &communitypb.CheckMembershipRequest{
		CommunityId: "comm-1",
		UserId:      "creator-1",
	})
	assert.NoError(t, err)
	assert.True(t, checkRes.IsMember)
	assert.Equal(t, "owner", checkRes.Role)

	// 4. Request Join & Approve
	joinRes, err := svc.RequestJoin(context.Background(), &communitypb.JoinActionRequest{
		CommunityId: "comm-1",
		UserId:      "user-2",
	})
	assert.NoError(t, err)
	assert.True(t, joinRes.Success)

	revJoinRes, err := svc.ReviewJoinRequest(context.Background(), &communitypb.ReviewJoinActionRequest{
		CommunityId:  "comm-1",
		ReviewerId:   "creator-1",
		TargetUserId: "user-2",
		Action:       "approve",
	})
	assert.NoError(t, err)
	assert.True(t, revJoinRes.Success)

	// 5. Promote to Moderator
	promoteRes, err := svc.UpdateMemberRole(context.Background(), &communitypb.UpdateMemberRoleRequest{
		CommunityId:  "comm-1",
		OwnerId:      "creator-1",
		TargetUserId: "user-2",
		NewRole:      "moderator",
	})
	assert.NoError(t, err)
	assert.True(t, promoteRes.Success)
}
