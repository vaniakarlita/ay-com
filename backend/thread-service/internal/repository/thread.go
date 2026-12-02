package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ThreadModel struct {
	ID               string
	UserID           string
	AuthorName       string
	AuthorUsername   string
	AuthorAvatarURL  string
	AuthorIsVerified bool
	Content          string
	ReplyPermission  string
	ViewPermission   string
	CommunityID      string
	CommunityName    string
	IsAd             bool
	ScheduledAt      *time.Time
	CreatedAt        time.Time
	ParentID         *string
	PinnedAt         *time.Time
	Categories       []string
	LikeCount        int32
	ReplyCount       int32
	RepostCount      int32
	BookmarkCount    int32
	LikedByMe        bool
	RepostedByMe     bool
	BookmarkedByMe   bool
	RepostedByName   string
	Media            []*MediaItem
	Poll             *PollModel
	CreatePoll       *CreatePollInput
}

type MediaItem struct {
	ID        string
	URL       string
	MediaType string
	Position  int32
}

type PollOptionModel struct {
	ID         string
	Text       string
	VoteCount  int32
	Percentage float64
}

type PollModel struct {
	ID            string
	Options       []*PollOptionModel
	TotalVotes    int32
	ExpiresAt     time.Time
	IsExpired     bool
	VotedOptionID string
}

type CreatePollInput struct {
	Options         []string
	DurationMinutes int32
}

type CategoryModel struct {
	ID   string
	Name string
}

type ThreadRepository interface {
	Create(ctx context.Context, t *ThreadModel, hashtags []string) error
	GetByID(ctx context.Context, id, viewerUserID string) (*ThreadModel, error)
	Delete(ctx context.Context, id, userID string) error
	ListForYou(ctx context.Context, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListFollowing(ctx context.Context, viewerUserID string, authorUserIDs []string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListReplies(ctx context.Context, parentID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListCategories(ctx context.Context) ([]CategoryModel, error)
	CreateCategory(ctx context.Context, name string) (*CategoryModel, error)
	UpdateCategory(ctx context.Context, id, name string) (*CategoryModel, error)
	DeleteCategory(ctx context.Context, id string) error
	Like(ctx context.Context, threadID, userID string) error
	Unlike(ctx context.Context, threadID, userID string) error
	Repost(ctx context.Context, threadID, userID string) error
	Unrepost(ctx context.Context, threadID, userID string) error
	Bookmark(ctx context.Context, threadID, userID string) error
	Unbookmark(ctx context.Context, threadID, userID string) error
	GetCountsAndStatus(ctx context.Context, threadID, userID string) (likes, reposts, bookmarks int32, isLiked, isReposted, isBookmarked bool, err error)
	ListBookmarks(ctx context.Context, userID, query string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListUserThreads(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListUserReplies(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListUserLikes(ctx context.Context, targetUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListUserMedia(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	VotePoll(ctx context.Context, threadID, userID, optionID string) (*PollModel, error)
	TogglePin(ctx context.Context, threadID, userID string) (bool, error)
	SetPin(ctx context.Context, threadID, userID string, pin bool) (bool, error)
	GetTrendingHashtags(ctx context.Context, limit int) ([]TrendingHashtagModel, error)
	SearchThreads(ctx context.Context, query, hashtag, category, sort, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
	ListCommunityThreads(ctx context.Context, communityID, sort, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error)
}

type TrendingHashtagModel struct {
	Hashtag string
	Count   int64
}

type pgThreadRepo struct {
	pool *pgxpool.Pool
}

func NewThreadRepository(pool *pgxpool.Pool) ThreadRepository {
	return &pgThreadRepo{pool: pool}
}

func (r *pgThreadRepo) Create(ctx context.Context, t *ThreadModel, hashtags []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO threads (
			user_id, author_name, author_username, author_avatar_url, author_is_verified,
			content, reply_permission, view_permission, community_id, community_name, is_ad, scheduled_at, parent_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, created_at
	`

	var scheduled *time.Time
	if t.ScheduledAt != nil && !t.ScheduledAt.IsZero() {
		scheduled = t.ScheduledAt
	}

	var parentUUID *string
	if t.ParentID != nil && *t.ParentID != "" {
		parentUUID = t.ParentID
	}

	err = tx.QueryRow(ctx, query,
		t.UserID, t.AuthorName, t.AuthorUsername, t.AuthorAvatarURL, t.AuthorIsVerified,
		t.Content, t.ReplyPermission, t.ViewPermission, t.CommunityID, t.CommunityName, t.IsAd, scheduled, parentUUID,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert thread: %w", err)
	}

	for _, cat := range t.Categories {
		cleanCat := strings.TrimSpace(cat)
		if cleanCat == "" {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO thread_categories (thread_id, category_name)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, t.ID, cleanCat)
		if err != nil {
			return fmt.Errorf("insert category: %w", err)
		}
	}

	for _, tag := range hashtags {
		cleanTag := strings.TrimSpace(strings.ToLower(tag))
		if cleanTag == "" {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO hashtags (tag) VALUES ($1)
			ON CONFLICT (tag) DO NOTHING
		`, cleanTag)
		if err != nil {
			return fmt.Errorf("upsert hashtag: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO thread_hashtags (thread_id, hashtag)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, t.ID, cleanTag)
		if err != nil {
			return fmt.Errorf("insert thread_hashtag: %w", err)
		}
	}

	for i, m := range t.Media {
		if m == nil || strings.TrimSpace(m.URL) == "" {
			continue
		}
		mt := m.MediaType
		if mt != "image" && mt != "gif" && mt != "video" {
			mt = "image"
		}
		var mediaID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO thread_media (thread_id, url, media_type, position)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, t.ID, strings.TrimSpace(m.URL), mt, i).Scan(&mediaID); err != nil {
			return fmt.Errorf("insert thread_media: %w", err)
		}
		m.ID = mediaID
		m.MediaType = mt
		m.Position = int32(i)
	}

	if t.CreatePoll != nil && len(t.CreatePoll.Options) >= 2 {
		dur := t.CreatePoll.DurationMinutes
		if dur < 5 {
			dur = 1440
		}
		expiresAt := t.CreatedAt.Add(time.Duration(dur) * time.Minute)
		var pollID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO thread_polls (thread_id, expires_at)
			VALUES ($1, $2)
			RETURNING id
		`, t.ID, expiresAt).Scan(&pollID); err != nil {
			return fmt.Errorf("insert thread_poll: %w", err)
		}

		poll := &PollModel{
			ID:        pollID,
			ExpiresAt: expiresAt,
		}
		for i, optText := range t.CreatePoll.Options {
			cleanOpt := strings.TrimSpace(optText)
			if cleanOpt == "" {
				continue
			}
			var optID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO poll_options (poll_id, option_text, position)
				VALUES ($1, $2, $3)
				RETURNING id
			`, pollID, cleanOpt, i).Scan(&optID); err != nil {
				return fmt.Errorf("insert poll_option: %w", err)
			}
			poll.Options = append(poll.Options, &PollOptionModel{
				ID:   optID,
				Text: cleanOpt,
			})
		}
		t.Poll = poll
	}

	return tx.Commit(ctx)
}

func (r *pgThreadRepo) GetByID(ctx context.Context, id, viewerUserID string) (*ThreadModel, error) {
	query := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.id = $1
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
		GROUP BY t.id
	`
	t := &ThreadModel{}
	var parentUUID *string
	err := r.pool.QueryRow(ctx, query, id, viewerUserID).Scan(
		&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
		&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
		&parentUUID,
		&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("query thread: %w", err)
	}
	t.ParentID = parentUUID
	if err := r.attachExtras(ctx, []*ThreadModel{t}, viewerUserID); err != nil {
		return nil, err
	}
	return t, nil
}

func (r *pgThreadRepo) Delete(ctx context.Context, id, userID string) error {
	res, err := r.pool.Exec(ctx, `DELETE FROM threads WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete thread: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("thread not found or unauthorized")
	}
	return nil
}

func (r *pgThreadRepo) ListForYou(ctx context.Context, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var rows pgx.Rows
	var err error

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $1::uuid) END as liked_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $1::uuid) END as reposted_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $1::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.is_ad = false
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW() OR ($1 != '' AND t.user_id = $1::uuid))
		  AND (t.view_permission != 'only_me' OR ($1 != '' AND t.user_id = $1::uuid))
	`

	if cursor.IsZero() {
		query := baseQuery + `
			GROUP BY t.id
			ORDER BY t.created_at DESC
			LIMIT $2
		`
		rows, err = r.pool.Query(ctx, query, viewerUserID, limit)
	} else {
		query := baseQuery + `
			AND t.created_at < $2
			GROUP BY t.id
			ORDER BY t.created_at DESC
			LIMIT $3
		`
		rows, err = r.pool.Query(ctx, query, viewerUserID, cursor, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("query feed: %w", err)
	}
	defer rows.Close()

	var threads []*ThreadModel
	for rows.Next() {
		t := &ThreadModel{}
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&t.Categories, &t.LikeCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan thread: %w", err)
		}
		threads = append(threads, t)
	}

	adQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $1::uuid) END as liked_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $1::uuid) END as reposted_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $1::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.is_ad = true
		GROUP BY t.id
		ORDER BY t.created_at DESC
		LIMIT 1
	`
	adRow := r.pool.QueryRow(ctx, adQuery, viewerUserID)
	ad := &ThreadModel{}
	if err := adRow.Scan(
		&ad.ID, &ad.UserID, &ad.AuthorName, &ad.AuthorUsername, &ad.AuthorAvatarURL, &ad.AuthorIsVerified,
		&ad.Content, &ad.ReplyPermission, &ad.ViewPermission, &ad.CommunityID, &ad.CommunityName, &ad.IsAd, &ad.ScheduledAt, &ad.CreatedAt,
		&ad.Categories, &ad.LikeCount, &ad.RepostCount, &ad.BookmarkCount, &ad.LikedByMe, &ad.RepostedByMe, &ad.BookmarkedByMe,
	); err == nil && ad.ID != "" {
		var combined []*ThreadModel
		for i, th := range threads {
			combined = append(combined, th)
			if (i+1)%5 == 0 && th.ID != ad.ID {
				combined = append(combined, ad)
			}
		}
		threads = combined
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListFollowing(ctx context.Context, viewerUserID string, authorUserIDs []string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if len(authorUserIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var rows pgx.Rows
	var err error

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $1::uuid) END as liked_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $1::uuid) END as reposted_by_me,
			CASE WHEN $1 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $1::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.user_id = ANY($2::uuid[])
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($1 != '' AND t.user_id = $1::uuid))
	`

	if cursor.IsZero() {
		query := baseQuery + `
			GROUP BY t.id
			ORDER BY t.created_at DESC
			LIMIT $3
		`
		rows, err = r.pool.Query(ctx, query, viewerUserID, authorUserIDs, limit)
	} else {
		query := baseQuery + `
			AND t.created_at < $3
			GROUP BY t.id
			ORDER BY t.created_at DESC
			LIMIT $4
		`
		rows, err = r.pool.Query(ctx, query, viewerUserID, authorUserIDs, cursor, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("query following feed: %w", err)
	}
	defer rows.Close()

	var threads []*ThreadModel
	for rows.Next() {
		t := &ThreadModel{}
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&t.Categories, &t.LikeCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan thread: %w", err)
		}
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListCategories(ctx context.Context) ([]CategoryModel, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM categories ORDER BY name ASC`)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	defer rows.Close()

	var list []CategoryModel
	for rows.Next() {
		var c CategoryModel
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, nil
}

func (r *pgThreadRepo) CreateCategory(ctx context.Context, name string) (*CategoryModel, error) {
	var c CategoryModel
	err := r.pool.QueryRow(ctx, `
		INSERT INTO categories (name)
		VALUES ($1)
		RETURNING id, name
	`, name).Scan(&c.ID, &c.Name)
	if err != nil {
		return nil, fmt.Errorf("create category: %w", err)
	}
	return &c, nil
}

func (r *pgThreadRepo) UpdateCategory(ctx context.Context, id, name string) (*CategoryModel, error) {
	var c CategoryModel
	err := r.pool.QueryRow(ctx, `
		UPDATE categories
		SET name = $1
		WHERE id = $2::uuid
		RETURNING id, name
	`, name, id).Scan(&c.ID, &c.Name)
	if err != nil {
		return nil, fmt.Errorf("update category: %w", err)
	}
	return &c, nil
}

func (r *pgThreadRepo) DeleteCategory(ctx context.Context, id string) error {
	res, err := r.pool.Exec(ctx, `DELETE FROM categories WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("category not found")
	}
	return nil
}

func (r *pgThreadRepo) Like(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO likes (user_id, thread_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) Unlike(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM likes
		WHERE user_id = $1::uuid AND thread_id = $2::uuid
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) Repost(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO reposts (user_id, thread_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) Unrepost(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM reposts
		WHERE user_id = $1::uuid AND thread_id = $2::uuid
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) Bookmark(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO bookmarks (user_id, thread_id)
		VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) Unbookmark(ctx context.Context, threadID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM bookmarks
		WHERE user_id = $1::uuid AND thread_id = $2::uuid
	`, userID, threadID)
	return err
}

func (r *pgThreadRepo) GetCountsAndStatus(ctx context.Context, threadID, userID string) (likes, reposts, bookmarks int32, isLiked, isReposted, isBookmarked bool, err error) {
	query := `
		SELECT 
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = $1::uuid),
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = $1::uuid),
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = $1::uuid),
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = $1::uuid AND user_id = $2::uuid) END,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = $1::uuid AND user_id = $2::uuid) END,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = $1::uuid AND user_id = $2::uuid) END
	`
	err = r.pool.QueryRow(ctx, query, threadID, userID).Scan(&likes, &reposts, &bookmarks, &isLiked, &isReposted, &isBookmarked)
	return
}

func (r *pgThreadRepo) ListBookmarks(ctx context.Context, userID, query string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	searchPattern := ""
	if strings.TrimSpace(query) != "" {
		searchPattern = "%" + strings.TrimSpace(query) + "%"
	}

	var rows pgx.Rows
	var err error

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, b.created_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $1::uuid) as liked_by_me,
			EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $1::uuid) as reposted_by_me,
			true as bookmarked_by_me
		FROM bookmarks b
		JOIN threads t ON t.id = b.thread_id
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE b.user_id = $1::uuid
		  AND (t.view_permission != 'only_me' OR t.user_id = $1::uuid)
	`

	if searchPattern != "" {
		baseQuery += ` AND (t.content ILIKE $2 OR t.author_name ILIKE $2 OR t.author_username ILIKE $2)`
		if cursor.IsZero() {
			q := baseQuery + `
				GROUP BY t.id, b.created_at
				ORDER BY b.created_at DESC
				LIMIT $3
			`
			rows, err = r.pool.Query(ctx, q, userID, searchPattern, limit)
		} else {
			q := baseQuery + `
				AND b.created_at < $3
				GROUP BY t.id, b.created_at
				ORDER BY b.created_at DESC
				LIMIT $4
			`
			rows, err = r.pool.Query(ctx, q, userID, searchPattern, cursor, limit)
		}
	} else {
		if cursor.IsZero() {
			q := baseQuery + `
				GROUP BY t.id, b.created_at
				ORDER BY b.created_at DESC
				LIMIT $2
			`
			rows, err = r.pool.Query(ctx, q, userID, limit)
		} else {
			q := baseQuery + `
				AND b.created_at < $2
				GROUP BY t.id, b.created_at
				ORDER BY b.created_at DESC
				LIMIT $3
			`
			rows, err = r.pool.Query(ctx, q, userID, cursor, limit)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("query bookmarks: %w", err)
	}
	defer rows.Close()

	var threads []*ThreadModel
	for rows.Next() {
		t := &ThreadModel{}
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&t.Categories, &t.LikeCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan bookmark: %w", err)
		}
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, userID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListReplies(ctx context.Context, parentID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var rows pgx.Rows
	var err error

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.parent_id = $1::uuid
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
	`

	if cursor.IsZero() {
		query := baseQuery + `
			GROUP BY t.id
			ORDER BY t.created_at ASC
			LIMIT $3
		`
		rows, err = r.pool.Query(ctx, query, parentID, viewerUserID, limit)
	} else {
		query := baseQuery + `
			AND t.created_at > $3
			GROUP BY t.id
			ORDER BY t.created_at ASC
			LIMIT $4
		`
		rows, err = r.pool.Query(ctx, query, parentID, viewerUserID, cursor, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("query replies: %w", err)
	}
	defer rows.Close()

	var threads []*ThreadModel
	for rows.Next() {
		t := &ThreadModel{}
		var parentUUID *string
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&parentUUID,
			&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan reply: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListUserThreads(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id, t.pinned_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.user_id = $1::uuid
		  AND t.parent_id IS NULL
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
	`

	var threads []*ThreadModel

	if cursor.IsZero() {
		pinnedQuery := baseQuery + `
			AND t.pinned_at IS NOT NULL
			GROUP BY t.id
			ORDER BY t.pinned_at DESC
			LIMIT 1
		`
		pinnedRows, err := r.pool.Query(ctx, pinnedQuery, authorUserID, viewerUserID)
		if err == nil {
			defer pinnedRows.Close()
			if pinnedRows.Next() {
				p := &ThreadModel{}
				var parentUUID *string
				if err := pinnedRows.Scan(
					&p.ID, &p.UserID, &p.AuthorName, &p.AuthorUsername, &p.AuthorAvatarURL, &p.AuthorIsVerified,
					&p.Content, &p.ReplyPermission, &p.ViewPermission, &p.CommunityID, &p.CommunityName, &p.IsAd, &p.ScheduledAt, &p.CreatedAt,
					&parentUUID, &p.PinnedAt,
					&p.Categories, &p.LikeCount, &p.ReplyCount, &p.RepostCount, &p.BookmarkCount, &p.LikedByMe, &p.RepostedByMe, &p.BookmarkedByMe,
				); err == nil {
					p.ParentID = parentUUID
					threads = append(threads, p)
				}
			}
		}

		unpinnedQuery := baseQuery + `
			AND t.pinned_at IS NULL
			GROUP BY t.id
			ORDER BY t.created_at DESC, t.id DESC
			LIMIT $3
		`
		rows, err := r.pool.Query(ctx, unpinnedQuery, authorUserID, viewerUserID, limit)
		if err != nil {
			return nil, fmt.Errorf("query user threads: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			t := &ThreadModel{}
			var parentUUID *string
			if err := rows.Scan(
				&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
				&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
				&parentUUID, &t.PinnedAt,
				&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
			); err != nil {
				return nil, fmt.Errorf("scan user thread: %w", err)
			}
			t.ParentID = parentUUID
			threads = append(threads, t)
		}
		if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
			return nil, err
		}
		return threads, nil
	}

	query := baseQuery + `
		AND t.pinned_at IS NULL
		AND t.created_at < $3
		GROUP BY t.id
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT $4
	`
	rows, err := r.pool.Query(ctx, query, authorUserID, viewerUserID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("query user threads: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		t := &ThreadModel{}
		var parentUUID *string
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&parentUUID, &t.PinnedAt,
			&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan user thread: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListUserReplies(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id, t.pinned_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.user_id = $1::uuid
		  AND t.parent_id IS NOT NULL
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
	`

	var threads []*ThreadModel

	if cursor.IsZero() {
		pinnedQuery := baseQuery + `
			AND t.pinned_at IS NOT NULL
			GROUP BY t.id
			ORDER BY t.pinned_at DESC
			LIMIT 1
		`
		pinnedRows, err := r.pool.Query(ctx, pinnedQuery, authorUserID, viewerUserID)
		if err == nil {
			defer pinnedRows.Close()
			if pinnedRows.Next() {
				p := &ThreadModel{}
				var parentUUID *string
				if err := pinnedRows.Scan(
					&p.ID, &p.UserID, &p.AuthorName, &p.AuthorUsername, &p.AuthorAvatarURL, &p.AuthorIsVerified,
					&p.Content, &p.ReplyPermission, &p.ViewPermission, &p.CommunityID, &p.CommunityName, &p.IsAd, &p.ScheduledAt, &p.CreatedAt,
					&parentUUID, &p.PinnedAt,
					&p.Categories, &p.LikeCount, &p.ReplyCount, &p.RepostCount, &p.BookmarkCount, &p.LikedByMe, &p.RepostedByMe, &p.BookmarkedByMe,
				); err == nil {
					p.ParentID = parentUUID
					threads = append(threads, p)
				}
			}
		}

		unpinnedQuery := baseQuery + `
			AND t.pinned_at IS NULL
			GROUP BY t.id
			ORDER BY t.created_at DESC, t.id DESC
			LIMIT $3
		`
		rows, err := r.pool.Query(ctx, unpinnedQuery, authorUserID, viewerUserID, limit)
		if err != nil {
			return nil, fmt.Errorf("query user replies: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			t := &ThreadModel{}
			var parentUUID *string
			if err := rows.Scan(
				&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
				&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
				&parentUUID, &t.PinnedAt,
				&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
			); err != nil {
				return nil, fmt.Errorf("scan user reply: %w", err)
			}
			t.ParentID = parentUUID
			threads = append(threads, t)
		}
		if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
			return nil, err
		}
		return threads, nil
	}

	query := baseQuery + `
		AND t.pinned_at IS NULL
		AND t.created_at < $3
		GROUP BY t.id
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT $4
	`
	rows, err := r.pool.Query(ctx, query, authorUserID, viewerUserID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("query user replies: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		t := &ThreadModel{}
		var parentUUID *string
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.AuthorName, &t.AuthorUsername, &t.AuthorAvatarURL, &t.AuthorIsVerified,
			&t.Content, &t.ReplyPermission, &t.ViewPermission, &t.CommunityID, &t.CommunityName, &t.IsAd, &t.ScheduledAt, &t.CreatedAt,
			&parentUUID, &t.PinnedAt,
			&t.Categories, &t.LikeCount, &t.ReplyCount, &t.RepostCount, &t.BookmarkCount, &t.LikedByMe, &t.RepostedByMe, &t.BookmarkedByMe,
		); err != nil {
			return nil, fmt.Errorf("scan user reply: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) ListUserLikes(ctx context.Context, targetUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var rows pgx.Rows
	var err error

	baseQuery := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id, t.pinned_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM likes l
		JOIN threads t ON t.id = l.thread_id
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE l.user_id = $1::uuid
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
	`

	if cursor.IsZero() {
		query := baseQuery + `
			GROUP BY t.id, l.created_at
			ORDER BY l.created_at DESC
			LIMIT $3
		`
		rows, err = r.pool.Query(ctx, query, targetUserID, viewerUserID, limit)
	} else {
		query := baseQuery + `
			AND l.created_at < $3
			GROUP BY t.id, l.created_at
			ORDER BY l.created_at DESC
			LIMIT $4
		`
		rows, err = r.pool.Query(ctx, query, targetUserID, viewerUserID, cursor, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("query user likes: %w", err)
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
			return nil, fmt.Errorf("scan liked thread: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) TogglePin(ctx context.Context, threadID, userID string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var parentID *string
	var pinnedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT parent_id, pinned_at 
		FROM threads 
		WHERE id = $1::uuid AND user_id = $2::uuid
	`, threadID, userID).Scan(&parentID, &pinnedAt)
	if err != nil {
		return false, fmt.Errorf("thread not found or unauthorized")
	}

	if pinnedAt != nil {
		_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE id = $1::uuid`, threadID)
		if err != nil {
			return false, fmt.Errorf("unpin failed: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return false, nil
	}

	if parentID == nil {
		_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE user_id = $1::uuid AND parent_id IS NULL`, userID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE user_id = $1::uuid AND parent_id IS NOT NULL`, userID)
	}
	if err != nil {
		return false, fmt.Errorf("clear existing pin: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NOW() WHERE id = $1::uuid`, threadID)
	if err != nil {
		return false, fmt.Errorf("pin failed: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *pgThreadRepo) SetPin(ctx context.Context, threadID, userID string, pin bool) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var parentID *string
	var pinnedAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT parent_id, pinned_at 
		FROM threads 
		WHERE id = $1::uuid AND user_id = $2::uuid
	`, threadID, userID).Scan(&parentID, &pinnedAt)
	if err != nil {
		return false, fmt.Errorf("thread not found or unauthorized")
	}

	if !pin {
		if pinnedAt != nil {
			_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE id = $1::uuid`, threadID)
			if err != nil {
				return false, fmt.Errorf("unpin failed: %w", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return false, nil
	}

	if parentID == nil {
		_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE user_id = $1::uuid AND parent_id IS NULL`, userID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NULL WHERE user_id = $1::uuid AND parent_id IS NOT NULL`, userID)
	}
	if err != nil {
		return false, fmt.Errorf("clear existing pin: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE threads SET pinned_at = NOW() WHERE id = $1::uuid`, threadID)
	if err != nil {
		return false, fmt.Errorf("pin failed: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *pgThreadRepo) GetTrendingHashtags(ctx context.Context, limit int) ([]TrendingHashtagModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	query := `
		SELECT hashtag, COUNT(*)::bigint as count
		FROM thread_hashtags th
		JOIN threads t ON t.id = th.thread_id
		WHERE t.parent_id IS NULL AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		GROUP BY hashtag
		ORDER BY count DESC, hashtag ASC
		LIMIT $1
	`
	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("query trending hashtags: %w", err)
	}
	defer rows.Close()

	var trends []TrendingHashtagModel
	for rows.Next() {
		var item TrendingHashtagModel
		if err := rows.Scan(&item.Hashtag, &item.Count); err != nil {
			return nil, fmt.Errorf("scan trending hashtag: %w", err)
		}
		trends = append(trends, item)
	}
	return trends, nil
}

func (r *pgThreadRepo) SearchThreads(ctx context.Context, query, hashtag, category, sort, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	var conditions []string
	var args []any
	argIdx := 1

	conditions = append(conditions, "t.parent_id IS NULL")
	conditions = append(conditions, "(t.scheduled_at IS NULL OR t.scheduled_at <= NOW())")

	if query != "" {
		conditions = append(conditions, fmt.Sprintf("t.content ILIKE '%%' || $%d || '%%'", argIdx))
		args = append(args, query)
		argIdx++
	}

	if hashtag != "" {
		tag := strings.TrimPrefix(hashtag, "#")
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM thread_hashtags WHERE thread_id = t.id AND hashtag = $%d)", argIdx))
		args = append(args, tag)
		argIdx++
	}

	if category != "" {
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM thread_categories WHERE thread_id = t.id AND category_name = $%d)", argIdx))
		args = append(args, category)
		argIdx++
	}

	viewerArgIdx := argIdx
	args = append(args, viewerUserID)
	argIdx++

	conditions = append(conditions, fmt.Sprintf("(t.view_permission != 'only_me' OR ($%d != '' AND t.user_id = $%d::uuid))", viewerArgIdx, viewerArgIdx))

	orderClause := "ORDER BY t.created_at DESC"
	if sort == "top" {
		orderClause = "ORDER BY like_count DESC, t.created_at DESC"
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
			CASE WHEN $%d = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $%d::uuid) END as liked_by_me,
			CASE WHEN $%d = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $%d::uuid) END as reposted_by_me,
			CASE WHEN $%d = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $%d::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE %s
	`, viewerArgIdx, viewerArgIdx, viewerArgIdx, viewerArgIdx, viewerArgIdx, viewerArgIdx, strings.Join(conditions, " AND "))

	if !cursor.IsZero() {
		baseQuery += fmt.Sprintf(" AND t.created_at < $%d", argIdx)
		args = append(args, cursor)
		argIdx++
	}

	baseQuery += fmt.Sprintf(`
		GROUP BY t.id
		%s
		LIMIT $%d
	`, orderClause, argIdx)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("search threads: %w", err)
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
			return nil, fmt.Errorf("scan search thread: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) attachExtras(ctx context.Context, threads []*ThreadModel, viewerUserID string) error {
	if len(threads) == 0 {
		return nil
	}

	threadIDs := make([]string, 0, len(threads))
	byID := make(map[string]*ThreadModel, len(threads))
	for _, t := range threads {
		if t != nil && t.ID != "" {
			threadIDs = append(threadIDs, t.ID)
			byID[t.ID] = t
		}
	}
	if len(threadIDs) == 0 {
		return nil
	}

	mRows, err := r.pool.Query(ctx, `
		SELECT id, thread_id, url, media_type, position
		FROM thread_media
		WHERE thread_id = ANY($1::uuid[])
		ORDER BY position ASC
	`, threadIDs)
	if err != nil {
		return fmt.Errorf("query thread_media: %w", err)
	}
	defer mRows.Close()

	for mRows.Next() {
		var m MediaItem
		var tid string
		if err := mRows.Scan(&m.ID, &tid, &m.URL, &m.MediaType, &m.Position); err != nil {
			return fmt.Errorf("scan thread_media: %w", err)
		}
		if t, ok := byID[tid]; ok {
			t.Media = append(t.Media, &m)
		}
	}

	pRows, err := r.pool.Query(ctx, `
		SELECT p.id, p.thread_id, p.expires_at,
		       o.id, o.option_text,
		       (SELECT COUNT(*)::int FROM poll_votes v WHERE v.option_id = o.id) AS vote_count,
		       CASE WHEN $2 = '' THEN '' ELSE COALESCE((SELECT v.option_id::text FROM poll_votes v WHERE v.poll_id = p.id AND v.user_id = $2::uuid LIMIT 1), '') END AS voted_option_id
		FROM thread_polls p
		JOIN poll_options o ON o.poll_id = p.id
		WHERE p.thread_id = ANY($1::uuid[])
		ORDER BY o.position ASC
	`, threadIDs, viewerUserID)
	if err != nil {
		return fmt.Errorf("query thread_polls: %w", err)
	}
	defer pRows.Close()

	now := time.Now()
	for pRows.Next() {
		var pollID, tid, optID, optText, votedOptID string
		var expiresAt time.Time
		var voteCount int32
		if err := pRows.Scan(&pollID, &tid, &expiresAt, &optID, &optText, &voteCount, &votedOptID); err != nil {
			return fmt.Errorf("scan thread_poll: %w", err)
		}
		t, ok := byID[tid]
		if !ok {
			continue
		}
		if t.Poll == nil {
			t.Poll = &PollModel{
				ID:            pollID,
				ExpiresAt:     expiresAt,
				IsExpired:     now.After(expiresAt),
				VotedOptionID: votedOptID,
			}
		}
		t.Poll.Options = append(t.Poll.Options, &PollOptionModel{
			ID:        optID,
			Text:      optText,
			VoteCount: voteCount,
		})
		t.Poll.TotalVotes += voteCount
	}

	for _, t := range threads {
		if t.Poll == nil {
			continue
		}
		for _, opt := range t.Poll.Options {
			if t.Poll.TotalVotes > 0 {
				opt.Percentage = float64(opt.VoteCount) * 100.0 / float64(t.Poll.TotalVotes)
			}
		}
	}

	return nil
}

func (r *pgThreadRepo) ListUserMedia(ctx context.Context, authorUserID, viewerUserID string, limit int, cursor time.Time) ([]*ThreadModel, error) {
	query := `
		SELECT 
			t.id, t.user_id, t.author_name, t.author_username, t.author_avatar_url, t.author_is_verified,
			t.content, t.reply_permission, t.view_permission, t.community_id, t.community_name, t.is_ad, t.scheduled_at, t.created_at,
			t.parent_id, t.pinned_at,
			COALESCE(ARRAY_AGG(DISTINCT tc.category_name) FILTER (WHERE tc.category_name IS NOT NULL), '{}') as categories,
			(SELECT COUNT(*)::int FROM likes WHERE thread_id = t.id) as like_count,
			(SELECT COUNT(*)::int FROM threads WHERE parent_id = t.id) as reply_count,
			(SELECT COUNT(*)::int FROM reposts WHERE thread_id = t.id) as repost_count,
			(SELECT COUNT(*)::int FROM bookmarks WHERE thread_id = t.id) as bookmark_count,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM likes WHERE thread_id = t.id AND user_id = $2::uuid) END as liked_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM reposts WHERE thread_id = t.id AND user_id = $2::uuid) END as reposted_by_me,
			CASE WHEN $2 = '' THEN false ELSE EXISTS (SELECT 1 FROM bookmarks WHERE thread_id = t.id AND user_id = $2::uuid) END as bookmarked_by_me
		FROM threads t
		LEFT JOIN thread_categories tc ON tc.thread_id = t.id
		WHERE t.user_id = $1
		  AND t.parent_id IS NULL
		  AND (t.scheduled_at IS NULL OR t.scheduled_at <= NOW())
		  AND (t.view_permission != 'only_me' OR ($2 != '' AND t.user_id = $2::uuid))
		  AND EXISTS (SELECT 1 FROM thread_media tm WHERE tm.thread_id = t.id)
		  AND t.created_at < $3
		GROUP BY t.id
		ORDER BY t.created_at DESC, t.id DESC
		LIMIT $4
	`
	rows, err := r.pool.Query(ctx, query, authorUserID, viewerUserID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("query user media threads: %w", err)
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
			return nil, fmt.Errorf("scan user media thread: %w", err)
		}
		t.ParentID = parentUUID
		threads = append(threads, t)
	}

	if err := r.attachExtras(ctx, threads, viewerUserID); err != nil {
		return nil, err
	}

	return threads, nil
}

func (r *pgThreadRepo) VotePoll(ctx context.Context, threadID, userID, optionID string) (*PollModel, error) {
	var pollID string
	var expiresAt time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT p.id, p.expires_at
		FROM thread_polls p
		JOIN poll_options o ON o.poll_id = p.id
		WHERE p.thread_id = $1 AND o.id = $2
	`, threadID, optionID).Scan(&pollID, &expiresAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("poll or option not found")
		}
		return nil, fmt.Errorf("lookup poll: %w", err)
	}

	if time.Now().After(expiresAt) {
		return nil, fmt.Errorf("poll has expired")
	}

	tag, err := r.pool.Exec(ctx, `
		INSERT INTO poll_votes (poll_id, user_id, option_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (poll_id, user_id) DO NOTHING
	`, pollID, userID, optionID)
	if err != nil {
		return nil, fmt.Errorf("insert poll vote: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("already voted in this poll")
	}

	dummy := &ThreadModel{ID: threadID}
	if err := r.attachExtras(ctx, []*ThreadModel{dummy}, userID); err != nil {
		return nil, err
	}
	return dummy.Poll, nil
}
