package repository

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (r *pgThreadRepo) ListCommunityThreads(ctx context.Context, communityID, sort, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if communityID == "" {
		return nil, fmt.Errorf("community id required")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	whereClauses := []string{
		"t.community_id = $1",
		"(t.scheduled_at IS NULL OR t.scheduled_at <= NOW())",
	}
	args := []any{communityID}
	argIdx := 2

	var likeExpr, repostExpr, bookmarkExpr string
	if viewerUserID != "" {
		viewerPlaceholder := fmt.Sprintf("$%d::uuid", argIdx)
		args = append(args, viewerUserID)
		argIdx++
		whereClauses = append(whereClauses, fmt.Sprintf("(t.view_permission != 'only_me' OR t.user_id = %s)", viewerPlaceholder))
		likeExpr = fmt.Sprintf("EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = %s)", viewerPlaceholder)
		repostExpr = fmt.Sprintf("EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = %s)", viewerPlaceholder)
		bookmarkExpr = fmt.Sprintf("EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = %s)", viewerPlaceholder)
	} else {
		whereClauses = append(whereClauses, "t.view_permission != 'only_me'")
		likeExpr = "false"
		repostExpr = "false"
		bookmarkExpr = "false"
	}

	orderClause := "ORDER BY t.created_at DESC"
	if sort == "top" {
		orderClause = "ORDER BY like_count DESC, t.created_at DESC"
	}

	if !cursor.IsZero() {
		whereClauses = append(whereClauses, fmt.Sprintf("t.created_at < $%d", argIdx))
		args = append(args, cursor)
		argIdx++
	}

	baseQuery := fmt.Sprintf(`
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id, t.pinned_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			%s as liked_by_me,
			%s as reposted_by_me,
			%s as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE %s
		GROUP BY t.id
		%s
		LIMIT $%d
	`, likeExpr, repostExpr, bookmarkExpr, strings.Join(whereClauses, " AND "), orderClause, argIdx)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("list community threads: %w", err)
	}
	defer rows.Close()

	var threads []*ThreadModel
	for rows.Next() {
		t := &ThreadModel{}
		var parentUUID *string
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&parentUUID, &t.PinnedAt,
			&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan community thread: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}
