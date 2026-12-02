package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/thread-service/communitypb"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/parser"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/thread-service/threadpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ThreadService struct {
	threadpb.UnimplementedThreadServiceServer
	repo      repository.ThreadRepository
	rdb       *redis.Client
	logger    *slog.Logger
	notifier  *notifier.Publisher
	community communitypb.CommunityServiceClient
}

func NewThreadService(repo repository.ThreadRepository, rdb *redis.Client, logger *slog.Logger, notifPub ...*notifier.Publisher) *ThreadService {
	var pub *notifier.Publisher
	if len(notifPub) > 0 {
		pub = notifPub[0]
	}
	return &ThreadService{
		repo:     repo,
		rdb:      rdb,
		logger:   logger,
		notifier: pub,
	}
}

func (s *ThreadService) SetCommunityClient(commClient communitypb.CommunityServiceClient) {
	s.community = commClient
}

func (s *ThreadService) CreateThread(ctx context.Context, req *threadpb.CreateThreadRequest) (*threadpb.CreateThreadResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if req.Content == "" {
		return nil, status.Error(codes.InvalidArgument, "content cannot be empty")
	}

	if req.CommunityId != "" && s.community != nil {
		checkRes, err := s.community.CheckMembership(ctx, &communitypb.CheckMembershipRequest{
			CommunityId: req.CommunityId,
			UserId:      req.UserId,
		})
		if err != nil || !checkRes.IsMember || checkRes.Status != "approved" {
			return nil, status.Error(codes.PermissionDenied, "you must be an approved member to post in this community")
		}
	}

	replyPerm := req.ReplyPermission
	if replyPerm == "" {
		replyPerm = "everyone"
	}

	viewPerm := req.ViewPermission
	if viewPerm != "only_me" {
		viewPerm = "everyone"
	}

	var scheduledAt *time.Time
	if req.ScheduledAt != "" {
		if t, err := time.Parse(time.RFC3339, req.ScheduledAt); err == nil {
			scheduledAt = &t
		}
	}

	hashtags := parser.ExtractHashtags(req.Content)

	var parentID *string
	if req.ParentId != "" {
		parentID = &req.ParentId
	}

	var media []*repository.MediaItem
	if len(req.Media) > 4 {
		return nil, status.Error(codes.InvalidArgument, "maximum 4 media items allowed")
	}
	for i, m := range req.Media {
		u := strings.TrimSpace(m.GetUrl())
		if u == "" {
			continue
		}
		mt := m.GetMediaType()
		if mt != "image" && mt != "gif" && mt != "video" {
			mt = "image"
		}
		media = append(media, &repository.MediaItem{
			URL:       u,
			MediaType: mt,
			Position:  int32(i),
		})
	}

	var createPoll *repository.CreatePollInput
	if req.Poll != nil && len(req.Poll.Options) > 0 {
		var cleanOpts []string
		for _, o := range req.Poll.Options {
			trimmed := strings.TrimSpace(o)
			if trimmed != "" {
				if len(trimmed) > 100 {
					return nil, status.Error(codes.InvalidArgument, "poll option must be 100 characters or fewer")
				}
				cleanOpts = append(cleanOpts, trimmed)
			}
		}
		if len(cleanOpts) < 2 || len(cleanOpts) > 4 {
			return nil, status.Error(codes.InvalidArgument, "poll must have between 2 and 4 options")
		}
		dur := req.Poll.DurationMinutes
		if dur < 5 {
			dur = 1440
		} else if dur > 10080 {
			dur = 10080
		}
		createPoll = &repository.CreatePollInput{
			Options:         cleanOpts,
			DurationMinutes: dur,
		}
	}

	model := &repository.ThreadModel{
		UserID:           req.UserId,
		AuthorName:       req.AuthorName,
		AuthorUsername:   req.AuthorUsername,
		AuthorAvatarURL:  req.AuthorAvatarUrl,
		AuthorIsVerified: req.AuthorIsVerified,
		Content:          req.Content,
		ReplyPermission:  replyPerm,
		ViewPermission:   viewPerm,
		CommunityID:      req.CommunityId,
		IsAd:             req.IsAd,
		ScheduledAt:      scheduledAt,
		ParentID:         parentID,
		Categories:       req.Categories,
		Media:            media,
		CreatePoll:       createPoll,
	}

	if err := s.repo.Create(ctx, model, hashtags); err != nil {
		s.logger.Error("failed to create thread", "error", err, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to create thread: %v", err)
	}

	if s.notifier != nil {
		s.notifier.PublishThreadEmbedding(notifier.ThreadEmbeddingEvent{
			Type:        "thread.created",
			ThreadID:    model.ID,
			AuthorID:    model.UserID,
			CommunityID: model.CommunityID,
			Content:     model.Content,
		})
	}

	s.logger.Info("thread created", "thread_id", model.ID, "user_id", req.UserId, "is_ad", model.IsAd)

	return &threadpb.CreateThreadResponse{
		Thread: toProtoThread(model),
	}, nil
}

func (s *ThreadService) GetThread(ctx context.Context, req *threadpb.GetThreadRequest) (*threadpb.GetThreadResponse, error) {
	if req.ThreadId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id is required")
	}

	t, err := s.repo.GetByID(ctx, req.ThreadId, req.ViewerUserId)
	if err != nil {
		s.logger.Error("failed to get thread", "error", err, "thread_id", req.ThreadId)
		return nil, status.Errorf(codes.Internal, "failed to get thread: %v", err)
	}
	if t == nil {
		return nil, status.Error(codes.NotFound, "thread not found")
	}

	return &threadpb.GetThreadResponse{
		Thread: toProtoThread(t),
	}, nil
}

func (s *ThreadService) ListReplies(ctx context.Context, req *threadpb.ListRepliesRequest) (*threadpb.ListRepliesResponse, error) {
	if req.ParentId == "" {
		return nil, status.Error(codes.InvalidArgument, "parent_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	replies, err := s.repo.ListReplies(ctx, req.ParentId, req.ViewerUserId, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list replies", "error", err, "parent_id", req.ParentId)
		return nil, status.Errorf(codes.Internal, "failed to list replies: %v", err)
	}

	protoReplies := make([]*threadpb.Thread, len(replies))
	var nextCursor string
	for i, t := range replies {
		protoReplies[i] = toProtoThread(t)
		if i == len(replies)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListRepliesResponse{
		Replies:    protoReplies,
		NextCursor: nextCursor,
		HasMore:    len(replies) >= limit,
	}, nil
}

func (s *ThreadService) filterCommunityThreads(ctx context.Context, threads []*repository.ThreadModel, viewerUserID string) []*repository.ThreadModel {
	if len(threads) == 0 {
		return threads
	}

	communityIDsMap := make(map[string]bool)
	for _, t := range threads {
		if t.CommunityID != "" {
			communityIDsMap[t.CommunityID] = true
		}
	}
	if len(communityIDsMap) == 0 {
		return threads
	}

	allowedCommunities := make(map[string]bool)
	if viewerUserID != "" && s.community != nil {
		cacheKey := fmt.Sprintf("comm_memberships:%s", viewerUserID)
		var cachedIDs []string
		if s.rdb != nil {
			if data, err := s.rdb.Get(ctx, cacheKey).Result(); err == nil && data != "" {
				_ = json.Unmarshal([]byte(data), &cachedIDs)
			}
		}

		if len(cachedIDs) == 0 {
			var ids []string
			for cid := range communityIDsMap {
				ids = append(ids, cid)
			}
			res, err := s.community.CheckMembershipsBatch(ctx, &communitypb.CheckMembershipsBatchRequest{
				UserId:       viewerUserID,
				CommunityIds: ids,
			})
			if err == nil && res != nil {
				cachedIDs = res.JoinedCommunityIds
				if s.rdb != nil {
					b, _ := json.Marshal(cachedIDs)
					s.rdb.Set(ctx, cacheKey, string(b), 1*time.Minute)
				}
			}
		}

		for _, cid := range cachedIDs {
			allowedCommunities[cid] = true
		}
	}

	filtered := make([]*repository.ThreadModel, 0, len(threads))
	for _, t := range threads {
		if t.CommunityID != "" && !allowedCommunities[t.CommunityID] {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered
}

func (s *ThreadService) ListFeed(ctx context.Context, req *threadpb.ListFeedRequest) (*threadpb.ListFeedResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListForYou(ctx, req.ViewerUserId, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list feed", "error", err, "user_id", req.ViewerUserId)
		return nil, status.Errorf(codes.Internal, "failed to list feed: %v", err)
	}

	threads = s.filterCommunityThreads(ctx, threads, req.ViewerUserId)

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) ListUserThreads(ctx context.Context, req *threadpb.ListUserThreadsRequest) (*threadpb.ListFeedResponse, error) {
	if req.AuthorUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "author_user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListUserThreads(ctx, req.AuthorUserId, req.ViewerUserId, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list user threads", "error", err, "author_user_id", req.AuthorUserId)
		return nil, status.Errorf(codes.Internal, "failed to list user threads: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) ListUserReplies(ctx context.Context, req *threadpb.ListUserThreadsRequest) (*threadpb.ListFeedResponse, error) {
	if req.AuthorUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "author_user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListUserReplies(ctx, req.AuthorUserId, req.ViewerUserId, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list user replies", "error", err, "author_user_id", req.AuthorUserId)
		return nil, status.Errorf(codes.Internal, "failed to list user replies: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) ListUserLikes(ctx context.Context, req *threadpb.ListUserThreadsRequest) (*threadpb.ListFeedResponse, error) {
	if req.AuthorUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "author_user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListUserLikes(ctx, req.AuthorUserId, req.ViewerUserId, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list user likes", "error", err, "author_user_id", req.AuthorUserId)
		return nil, status.Errorf(codes.Internal, "failed to list user likes: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) ListUserMedia(ctx context.Context, req *threadpb.ListUserThreadsRequest) (*threadpb.ListFeedResponse, error) {
	if req.AuthorUserId == "" {
		return nil, status.Error(codes.InvalidArgument, "author_user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	cursor := time.Now().Add(time.Second)
	if req.Cursor != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursor = parsed
		} else if parsed, err := time.Parse(time.RFC3339, req.Cursor); err == nil {
			cursor = parsed
		}
	}

	threads, err := s.repo.ListUserMedia(ctx, req.AuthorUserId, req.ViewerUserId, limit, cursor)
	if err != nil {
		s.logger.Error("failed to list user media", "error", err)
		return nil, status.Error(codes.Internal, "failed to list user media")
	}

	var protoThreads []*threadpb.Thread
	for _, t := range threads {
		protoThreads = append(protoThreads, toProtoThread(t))
	}

	var nextCursor string
	if len(threads) > 0 {
		nextCursor = threads[len(threads)-1].CreatedAt.Format(time.RFC3339Nano)
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) VotePoll(ctx context.Context, req *threadpb.VotePollRequest) (*threadpb.VotePollResponse, error) {
	if req.ThreadId == "" || req.UserId == "" || req.OptionId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id, user_id, and option_id are required")
	}

	poll, err := s.repo.VotePoll(ctx, req.ThreadId, req.UserId, req.OptionId)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "not found") {
			return nil, status.Error(codes.NotFound, msg)
		}
		if strings.Contains(msg, "expired") || strings.Contains(msg, "already voted") {
			return nil, status.Error(codes.FailedPrecondition, msg)
		}
		return nil, status.Errorf(codes.Internal, "failed to vote poll: %v", err)
	}

	return &threadpb.VotePollResponse{
		Poll: toProtoPoll(poll),
	}, nil
}

func (s *ThreadService) TogglePin(ctx context.Context, req *threadpb.TogglePinRequest) (*threadpb.TogglePinResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	isPinned, err := s.repo.TogglePin(ctx, req.ThreadId, req.UserId)
	if err != nil {
		s.logger.Error("failed to toggle pin", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to toggle pin: %v", err)
	}

	msg := "Thread pinned to profile"
	if !isPinned {
		msg = "Thread unpinned from profile"
	}

	return &threadpb.TogglePinResponse{
		Success:  true,
		IsPinned: isPinned,
		Message:  msg,
	}, nil
}

func (s *ThreadService) PinThread(ctx context.Context, req *threadpb.PinThreadRequest) (*threadpb.TogglePinResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	isPinned, err := s.repo.SetPin(ctx, req.ThreadId, req.UserId, true)
	if err != nil {
		s.logger.Error("failed to pin thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to pin thread: %v", err)
	}

	return &threadpb.TogglePinResponse{
		Success:  true,
		IsPinned: isPinned,
		Message:  "Thread pinned to profile",
	}, nil
}

func (s *ThreadService) UnpinThread(ctx context.Context, req *threadpb.PinThreadRequest) (*threadpb.TogglePinResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	isPinned, err := s.repo.SetPin(ctx, req.ThreadId, req.UserId, false)
	if err != nil {
		s.logger.Error("failed to unpin thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to unpin thread: %v", err)
	}

	return &threadpb.TogglePinResponse{
		Success:  true,
		IsPinned: isPinned,
		Message:  "Thread unpinned from profile",
	}, nil
}

func (s *ThreadService) ListFollowingFeed(ctx context.Context, req *threadpb.ListFollowingFeedRequest) (*threadpb.ListFeedResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListFollowing(ctx, req.ViewerUserId, req.AuthorUserIds, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list following feed", "error", err, "user_id", req.ViewerUserId)
		return nil, status.Errorf(codes.Internal, "failed to list following feed: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) DeleteThread(ctx context.Context, req *threadpb.DeleteThreadRequest) (*threadpb.DeleteThreadResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Delete(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Warn("failed to delete thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.PermissionDenied, "cannot delete thread: %v", err)
	}

	if s.notifier != nil {
		s.notifier.PublishThreadEmbedding(notifier.ThreadEmbeddingEvent{
			Type:     "thread.deleted",
			ThreadID: req.ThreadId,
		})
	}

	s.logger.Info("thread deleted", "thread_id", req.ThreadId, "user_id", req.UserId)
	return &threadpb.DeleteThreadResponse{
		Success: true,
		Message: "Thread deleted successfully",
	}, nil
}

func (s *ThreadService) GetCategories(ctx context.Context, req *threadpb.GetCategoriesRequest) (*threadpb.GetCategoriesResponse, error) {
	cats, err := s.repo.ListCategories(ctx)
	if err != nil {
		s.logger.Error("failed to list categories", "error", err)
		return nil, status.Errorf(codes.Internal, "failed to list categories: %v", err)
	}

	protoCats := make([]*threadpb.Category, len(cats))
	for i, c := range cats {
		protoCats[i] = &threadpb.Category{
			Id:   c.ID,
			Name: c.Name,
		}
	}

	return &threadpb.GetCategoriesResponse{
		Categories: protoCats,
	}, nil
}

func (s *ThreadService) CreateCategory(ctx context.Context, req *threadpb.CreateCategoryRequest) (*threadpb.CategoryResponse, error) {
	if req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}

	cat, err := s.repo.CreateCategory(ctx, req.Name)
	if err != nil {
		s.logger.Error("failed to create category", "error", err, "name", req.Name)
		return nil, status.Errorf(codes.Internal, "failed to create category: %v", err)
	}

	return &threadpb.CategoryResponse{
		Success: true,
		Message: "category created",
		Category: &threadpb.Category{
			Id:   cat.ID,
			Name: cat.Name,
		},
	}, nil
}

func (s *ThreadService) UpdateCategory(ctx context.Context, req *threadpb.UpdateCategoryRequest) (*threadpb.CategoryResponse, error) {
	if req.Id == "" || req.Name == "" {
		return nil, status.Error(codes.InvalidArgument, "id and name are required")
	}

	cat, err := s.repo.UpdateCategory(ctx, req.Id, req.Name)
	if err != nil {
		s.logger.Error("failed to update category", "error", err, "id", req.Id, "name", req.Name)
		return nil, status.Errorf(codes.Internal, "failed to update category: %v", err)
	}

	return &threadpb.CategoryResponse{
		Success: true,
		Message: "category updated",
		Category: &threadpb.Category{
			Id:   cat.ID,
			Name: cat.Name,
		},
	}, nil
}

func (s *ThreadService) DeleteCategory(ctx context.Context, req *threadpb.DeleteCategoryRequest) (*threadpb.CategoryResponse, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	if err := s.repo.DeleteCategory(ctx, req.Id); err != nil {
		s.logger.Error("failed to delete category", "error", err, "id", req.Id)
		return nil, status.Errorf(codes.Internal, "failed to delete category: %v", err)
	}

	return &threadpb.CategoryResponse{
		Success: true,
		Message: "category deleted",
	}, nil
}

func (s *ThreadService) LikeThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Like(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to like thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to like thread: %v", err)
	}

	if s.notifier != nil {
		go func() {
			t, err := s.repo.GetByID(context.Background(), req.ThreadId, "")
			if err == nil && t != nil && t.UserID != "" && t.UserID != req.UserId {
				thID := req.ThreadId
				s.notifier.Publish(context.Background(), notifier.Event{
					Type:     "like",
					UserID:   t.UserID,
					ActorID:  req.UserId,
					ThreadID: &thID,
				})
			}
		}()
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) UnlikeThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Unlike(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to unlike thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to unlike thread: %v", err)
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) RepostThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Repost(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to repost thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to repost thread: %v", err)
	}

	if s.notifier != nil {
		go func() {
			t, err := s.repo.GetByID(context.Background(), req.ThreadId, "")
			if err == nil && t != nil && t.UserID != "" && t.UserID != req.UserId {
				thID := req.ThreadId
				s.notifier.Publish(context.Background(), notifier.Event{
					Type:     "repost",
					UserID:   t.UserID,
					ActorID:  req.UserId,
					ThreadID: &thID,
				})
			}
		}()
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) UnrepostThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Unrepost(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to unrepost thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to unrepost thread: %v", err)
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) BookmarkThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Bookmark(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to bookmark thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to bookmark thread: %v", err)
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) UnbookmarkThread(ctx context.Context, req *threadpb.InteractionRequest) (*threadpb.InteractionResponse, error) {
	if req.ThreadId == "" || req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id and user_id are required")
	}

	if err := s.repo.Unbookmark(ctx, req.ThreadId, req.UserId); err != nil {
		s.logger.Error("failed to unbookmark thread", "error", err, "thread_id", req.ThreadId, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to unbookmark thread: %v", err)
	}

	likes, reposts, bookmarks, isLiked, isReposted, isBookmarked, err := s.repo.GetCountsAndStatus(ctx, req.ThreadId, req.UserId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get counts: %v", err)
	}

	return &threadpb.InteractionResponse{
		Success:        true,
		LikeCount:      likes,
		RepostCount:    reposts,
		BookmarkCount:  bookmarks,
		LikedByMe:      isLiked,
		RepostedByMe:   isReposted,
		BookmarkedByMe: isBookmarked,
	}, nil
}

func (s *ThreadService) ListBookmarks(ctx context.Context, req *threadpb.ListBookmarksRequest) (*threadpb.ListBookmarksResponse, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	threads, err := s.repo.ListBookmarks(ctx, req.UserId, req.Query, limit, cursorTime)
	if err != nil {
		s.logger.Error("failed to list bookmarks", "error", err, "user_id", req.UserId)
		return nil, status.Errorf(codes.Internal, "failed to list bookmarks: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListBookmarksResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func (s *ThreadService) GetTrendingHashtags(ctx context.Context, req *threadpb.GetTrendingHashtagsRequest) (*threadpb.GetTrendingHashtagsResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	cacheKey := fmt.Sprintf("trending:hashtags:%d", limit)
	if s.rdb != nil {
		cached, err := s.rdb.Get(ctx, cacheKey).Bytes()
		if err == nil && len(cached) > 0 {
			var trends []*threadpb.TrendingHashtag
			if err := json.Unmarshal(cached, &trends); err == nil {
				return &threadpb.GetTrendingHashtagsResponse{Trends: trends}, nil
			}
		}
	}

	list, err := s.repo.GetTrendingHashtags(ctx, limit)
	if err != nil {
		s.logger.Error("failed to get trending hashtags", "error", err)
		return nil, status.Errorf(codes.Internal, "failed to get trending hashtags: %v", err)
	}

	protoTrends := make([]*threadpb.TrendingHashtag, len(list))
	for i, item := range list {
		protoTrends[i] = &threadpb.TrendingHashtag{
			Hashtag: item.Hashtag,
			Count:   item.Count,
		}
	}

	if s.rdb != nil {
		if data, err := json.Marshal(protoTrends); err == nil {
			_ = s.rdb.Set(ctx, cacheKey, data, 2*time.Minute).Err()
		}
	}

	return &threadpb.GetTrendingHashtagsResponse{Trends: protoTrends}, nil
}

func (s *ThreadService) SearchThreads(ctx context.Context, req *threadpb.SearchThreadsRequest) (*threadpb.ListFeedResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var cursorTime time.Time
	if req.Cursor != "" {
		if t, err := time.Parse(time.RFC3339Nano, req.Cursor); err == nil {
			cursorTime = t
		} else if t, err := time.Parse(time.RFC3339, req.Cursor); err == nil {
			cursorTime = t
		}
	}

	var threads []*repository.ThreadModel
	var err error
	if strings.HasPrefix(req.Category, "community:") {
		communityID := strings.TrimPrefix(req.Category, "community:")
		threads, err = s.repo.ListCommunityThreads(ctx, communityID, req.Sort, req.ViewerUserId, limit, cursorTime)
	} else {
		threads, err = s.repo.SearchThreads(ctx, req.Query, req.Hashtag, req.Category, req.Sort, req.ViewerUserId, limit, cursorTime)
	}
	if err != nil {
		s.logger.Error("failed to search threads", "error", err, "query", req.Query, "hashtag", req.Hashtag)
		return nil, status.Errorf(codes.Internal, "failed to search threads: %v", err)
	}

	protoThreads := make([]*threadpb.Thread, len(threads))
	var nextCursor string
	for i, t := range threads {
		protoThreads[i] = toProtoThread(t)
		if i == len(threads)-1 {
			nextCursor = t.CreatedAt.Format(time.RFC3339Nano)
		}
	}

	return &threadpb.ListFeedResponse{
		Threads:    protoThreads,
		NextCursor: nextCursor,
		HasMore:    len(threads) >= limit,
	}, nil
}

func toProtoPoll(p *repository.PollModel) *threadpb.Poll {
	if p == nil {
		return nil
	}
	opts := make([]*threadpb.PollOption, 0, len(p.Options))
	for _, o := range p.Options {
		opts = append(opts, &threadpb.PollOption{
			Id:         o.ID,
			Text:       o.Text,
			VoteCount:  o.VoteCount,
			Percentage: o.Percentage,
		})
	}
	return &threadpb.Poll{
		Id:            p.ID,
		Options:       opts,
		TotalVotes:    p.TotalVotes,
		ExpiresAt:     p.ExpiresAt.Format(time.RFC3339),
		IsExpired:     p.IsExpired,
		VotedOptionId: p.VotedOptionID,
	}
}

func toProtoThread(m *repository.ThreadModel) *threadpb.Thread {
	schedStr := ""
	if m.ScheduledAt != nil && !m.ScheduledAt.IsZero() {
		schedStr = m.ScheduledAt.Format(time.RFC3339)
	}

	parentIDStr := ""
	if m.ParentID != nil {
		parentIDStr = *m.ParentID
	}

	pinnedAtStr := ""
	isPinned := false
	if m.PinnedAt != nil && !m.PinnedAt.IsZero() {
		isPinned = true
		pinnedAtStr = m.PinnedAt.Format(time.RFC3339)
	}

	media := make([]*threadpb.MediaItem, 0, len(m.Media))
	for _, item := range m.Media {
		media = append(media, &threadpb.MediaItem{
			Id:        item.ID,
			Url:       item.URL,
			MediaType: item.MediaType,
			Position:  item.Position,
		})
	}

	return &threadpb.Thread{
		Id:               m.ID,
		UserId:           m.UserID,
		AuthorName:       m.AuthorName,
		AuthorUsername:   m.AuthorUsername,
		AuthorAvatarUrl:  m.AuthorAvatarURL,
		AuthorIsVerified: m.AuthorIsVerified,
		Content:          m.Content,
		ReplyPermission:  m.ReplyPermission,
		ViewPermission:   m.ViewPermission,
		Categories:       m.Categories,
		CommunityId:      m.CommunityID,
		CommunityName:    m.CommunityName,
		IsAd:             m.IsAd,
		ScheduledAt:      schedStr,
		CreatedAt:        m.CreatedAt.Format(time.RFC3339),
		LikeCount:        m.LikeCount,
		ReplyCount:       m.ReplyCount,
		RepostCount:      m.RepostCount,
		BookmarkCount:    m.BookmarkCount,
		LikedByMe:        m.LikedByMe,
		RepostedByMe:     m.RepostedByMe,
		BookmarkedByMe:   m.BookmarkedByMe,
		RepostedByName:   m.RepostedByName,
		ParentId:         parentIDStr,
		IsPinned:         isPinned,
		PinnedAt:         pinnedAtStr,
		Media:            media,
		Poll:             toProtoPoll(m.Poll),
	}
}
