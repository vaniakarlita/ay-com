package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CommunityModel struct {
	ID          string
	Name        string
	Description string
	IconURL     string
	BannerURL   string
	Rules       []string
	Categories  []string
	CreatorID   string
	Status      string
	MemberCount int32
	CreatedAt   time.Time
	MyRole      string
	MyStatus    string
}

type MemberModel struct {
	UserID   string
	Role     string
	Status   string
	JoinedAt time.Time
}

type CategoryModel struct {
	ID   string
	Name string
}

type CommunityRepository interface {
	CreateCommunity(ctx context.Context, c *CommunityModel, categoryNames []string) error
	GetCommunity(ctx context.Context, communityID, viewerID string) (*CommunityModel, error)
	ListCommunities(ctx context.Context, viewerID, filter, query, category string, limit, offset int) ([]CommunityModel, int64, error)
	RequestJoin(ctx context.Context, communityID, userID string) error
	ReviewJoinRequest(ctx context.Context, communityID, reviewerID, targetUserID, action string) error
	ListMembers(ctx context.Context, communityID, viewerID, roleFilter, query string, limit, offset int) ([]MemberModel, int64, error)
	UpdateMemberRole(ctx context.Context, communityID, ownerID, targetUserID, newRole string) error
	CheckMembership(ctx context.Context, communityID, userID string) (isMember bool, role, status string, err error)
	CheckMembershipsBatch(ctx context.Context, userID string, communityIDs []string) ([]string, error)
	AdminReviewCommunity(ctx context.Context, communityID, action string) (*CommunityModel, error)
	ListCategories(ctx context.Context) ([]CategoryModel, error)
	CreateCategory(ctx context.Context, name string) (*CategoryModel, error)
	UpdateCategory(ctx context.Context, id, name string) (*CategoryModel, error)
	DeleteCategory(ctx context.Context, id string) error
}

type pgCommunityRepo struct {
	pool *pgxpool.Pool
}

func NewCommunityRepository(pool *pgxpool.Pool) CommunityRepository {
	return &pgCommunityRepo{pool: pool}
}

func (r *pgCommunityRepo) CreateCommunity(ctx context.Context, c *CommunityModel, categoryNames []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	rulesJSON, err := json.Marshal(c.Rules)
	if err != nil {
		rulesJSON = []byte("[]")
	}

	query := `
		INSERT INTO communities (name, description, icon_url, banner_url, rules, creator_id, status)
		VALUES ($1, $2, $3, $4, $5, $6::uuid, 'pending')
		RETURNING id::text, member_count, created_at, status
	`
	err = tx.QueryRow(ctx, query, c.Name, c.Description, c.IconURL, c.BannerURL, rulesJSON, c.CreatorID).
		Scan(&c.ID, &c.MemberCount, &c.CreatedAt, &c.Status)
	if err != nil {
		return fmt.Errorf("insert community: %w", err)
	}

	for _, catName := range categoryNames {
		catName = strings.TrimSpace(catName)
		if catName == "" {
			continue
		}
		var catID string
		err := tx.QueryRow(ctx, `
			INSERT INTO community_categories (name)
			VALUES ($1)
			ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
			RETURNING id::text
		`, catName).Scan(&catID)
		if err != nil {
			return fmt.Errorf("upsert category: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO community_category_mappings (community_id, category_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING
		`, c.ID, catID)
		if err != nil {
			return fmt.Errorf("insert mapping: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *pgCommunityRepo) GetCommunity(ctx context.Context, communityID, viewerID string) (*CommunityModel, error) {
	query := `
		SELECT 
			c.id::text, c.name, c.description, c.icon_url, c.banner_url, c.rules, c.creator_id::text,
			c.status, c.member_count, c.created_at,
			COALESCE(ARRAY_AGG(DISTINCT cc.name) FILTER (WHERE cc.name IS NOT NULL), '{}') as categories,
			COALESCE(cm.role, '') as my_role,
			COALESCE(cm.status, '') as my_status
		FROM communities c
		LEFT JOIN community_category_mappings ccm ON ccm.community_id = c.id
		LEFT JOIN community_categories cc ON cc.id = ccm.category_id
		LEFT JOIN community_members cm ON cm.community_id = c.id AND cm.user_id = $2::uuid
		WHERE c.id = $1::uuid
		GROUP BY c.id, cm.role, cm.status
	`

	var c CommunityModel
	var rulesRaw []byte
	err := r.pool.QueryRow(ctx, query, communityID, viewerID).Scan(
		&c.ID, &c.Name, &c.Description, &c.IconURL, &c.BannerURL, &rulesRaw, &c.CreatorID,
		&c.Status, &c.MemberCount, &c.CreatedAt, &c.Categories, &c.MyRole, &c.MyStatus,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get community: %w", err)
	}

	_ = json.Unmarshal(rulesRaw, &c.Rules)
	return &c, nil
}

func (r *pgCommunityRepo) ListCommunities(ctx context.Context, viewerID, filter, q, cat string, limit, offset int) ([]CommunityModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	whereConditions := []string{}
	args := []any{}

	if filter == "admin_pending" {
		whereConditions = append(whereConditions, "c.status = 'pending'")
	} else if filter == "joined" {
		whereConditions = append(whereConditions, "c.status = 'approved'")
		args = append(args, viewerID)
		whereConditions = append(whereConditions, fmt.Sprintf("EXISTS (SELECT 1 FROM community_members cm WHERE cm.community_id = c.id AND cm.user_id = $%d::uuid AND cm.status = 'approved')", len(args)))
	} else if filter == "pending" {
		whereConditions = append(whereConditions, "c.status = 'approved'")
		args = append(args, viewerID)
		whereConditions = append(whereConditions, fmt.Sprintf("EXISTS (SELECT 1 FROM community_members cm WHERE cm.community_id = c.id AND cm.user_id = $%d::uuid AND cm.status = 'pending')", len(args)))
	} else {
		whereConditions = append(whereConditions, "c.status = 'approved'")
		if viewerID != "" {
			args = append(args, viewerID)
			whereConditions = append(whereConditions, fmt.Sprintf("NOT EXISTS (SELECT 1 FROM community_members cm WHERE cm.community_id = c.id AND cm.user_id = $%d::uuid)", len(args)))
		}
	}

	if strings.TrimSpace(q) != "" {
		args = append(args, "%"+strings.TrimSpace(q)+"%")
		whereConditions = append(whereConditions, fmt.Sprintf("(c.name ILIKE $%d OR c.description ILIKE $%d)", len(args), len(args)))
	}

	if strings.TrimSpace(cat) != "" {
		args = append(args, strings.TrimSpace(cat))
		whereConditions = append(whereConditions, fmt.Sprintf("EXISTS (SELECT 1 FROM community_category_mappings ccm JOIN community_categories cc ON cc.id = ccm.category_id WHERE ccm.community_id = c.id AND cc.name = $%d)", len(args)))
	}

	whereClause := ""
	if len(whereConditions) > 0 {
		whereClause = "WHERE " + strings.Join(whereConditions, " AND ")
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM communities c %s", whereClause)
	var total int64
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count communities: %w", err)
	}

	selectArgs := make([]any, len(args))
	copy(selectArgs, args)

	memberJoin := ""
	memberCols := "'' as my_role, '' as my_status"
	groupBy := "GROUP BY c.id"
	if viewerID != "" {
		selectArgs = append(selectArgs, viewerID)
		memberJoin = fmt.Sprintf("LEFT JOIN community_members cm ON cm.community_id = c.id AND cm.user_id = $%d::uuid", len(selectArgs))
		memberCols = "COALESCE(cm.role, '') as my_role, COALESCE(cm.status, '') as my_status"
		groupBy = "GROUP BY c.id, cm.role, cm.status"
	}

	selectArgs = append(selectArgs, limit, offset)
	limitIdx := len(selectArgs) - 1
	offsetIdx := len(selectArgs)

	selectQuery := fmt.Sprintf(`
		SELECT 
			c.id::text, c.name, c.description, c.icon_url, c.banner_url, c.rules, c.creator_id::text,
			c.status, c.member_count, c.created_at,
			COALESCE(ARRAY_AGG(DISTINCT cc.name) FILTER (WHERE cc.name IS NOT NULL), '{}') as categories,
			%s
		FROM communities c
		LEFT JOIN community_category_mappings ccm ON ccm.community_id = c.id
		LEFT JOIN community_categories cc ON cc.id = ccm.category_id
		%s
		%s
		%s
		ORDER BY c.member_count DESC, c.created_at DESC
		LIMIT $%d OFFSET $%d
	`, memberCols, memberJoin, whereClause, groupBy, limitIdx, offsetIdx)

	rows, err := r.pool.Query(ctx, selectQuery, selectArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query communities: %w", err)
	}
	defer rows.Close()

	var list []CommunityModel
	for rows.Next() {
		var it CommunityModel
		var rulesRaw []byte
		if err := rows.Scan(
			&it.ID, &it.Name, &it.Description, &it.IconURL, &it.BannerURL, &rulesRaw, &it.CreatorID,
			&it.Status, &it.MemberCount, &it.CreatedAt, &it.Categories, &it.MyRole, &it.MyStatus,
		); err != nil {
			return nil, 0, fmt.Errorf("scan community: %w", err)
		}
		_ = json.Unmarshal(rulesRaw, &it.Rules)
		list = append(list, it)
	}

	return list, total, nil
}

func (r *pgCommunityRepo) RequestJoin(ctx context.Context, communityID, userID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO community_members (community_id, user_id, role, status)
		VALUES ($1::uuid, $2::uuid, 'member', 'pending')
		ON CONFLICT (community_id, user_id) DO NOTHING
	`, communityID, userID)
	return err
}

func (r *pgCommunityRepo) ReviewJoinRequest(ctx context.Context, communityID, reviewerID, targetUserID, action string) error {
	var reviewerRole string
	err := r.pool.QueryRow(ctx, `
		SELECT role FROM community_members
		WHERE community_id = $1::uuid AND user_id = $2::uuid AND status = 'approved'
	`, communityID, reviewerID).Scan(&reviewerRole)
	if err != nil || (reviewerRole != "owner" && reviewerRole != "moderator") {
		return fmt.Errorf("permission denied: only owner or moderator can review join requests")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if action == "approve" {
		res, err := tx.Exec(ctx, `
			UPDATE community_members
			SET status = 'approved', joined_at = NOW()
			WHERE community_id = $1::uuid AND user_id = $2::uuid AND status = 'pending'
		`, communityID, targetUserID)
		if err != nil {
			return err
		}
		if res.RowsAffected() > 0 {
			_, _ = tx.Exec(ctx, `UPDATE communities SET member_count = member_count + 1 WHERE id = $1::uuid`, communityID)
		}
	} else {
		_, err = tx.Exec(ctx, `
			DELETE FROM community_members
			WHERE community_id = $1::uuid AND user_id = $2::uuid AND status = 'pending'
		`, communityID, targetUserID)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *pgCommunityRepo) ListMembers(ctx context.Context, communityID, viewerID, roleFilter, q string, limit, offset int) ([]MemberModel, int64, error) {
	if limit <= 0 || limit > 50 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	whereConditions := []string{"cm.community_id = $1::uuid"}
	args := []any{communityID}

	if roleFilter == "moderators" {
		whereConditions = append(whereConditions, "cm.role IN ('owner', 'moderator') AND cm.status = 'approved'")
	} else if roleFilter == "members" {
		whereConditions = append(whereConditions, "cm.role = 'member' AND cm.status = 'approved'")
	} else if roleFilter == "pending" {
		whereConditions = append(whereConditions, "cm.status = 'pending'")
	} else {
		whereConditions = append(whereConditions, "cm.status = 'approved'")
	}

	whereClause := "WHERE " + strings.Join(whereConditions, " AND ")

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM community_members cm %s", whereClause)
	var total int64
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	selectQuery := fmt.Sprintf(`
		SELECT cm.user_id::text, cm.role, cm.status, cm.joined_at
		FROM community_members cm
		%s
		ORDER BY 
			CASE cm.role WHEN 'owner' THEN 1 WHEN 'moderator' THEN 2 ELSE 3 END,
			cm.joined_at ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, len(args)+1, len(args)+2)

	args = append(args, limit, offset)
	rows, err := r.pool.Query(ctx, selectQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []MemberModel
	for rows.Next() {
		var m MemberModel
		if err := rows.Scan(&m.UserID, &m.Role, &m.Status, &m.JoinedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, m)
	}

	return list, total, nil
}

func (r *pgCommunityRepo) UpdateMemberRole(ctx context.Context, communityID, ownerID, targetUserID, newRole string) error {
	var currentRole string
	err := r.pool.QueryRow(ctx, `
		SELECT role FROM community_members
		WHERE community_id = $1::uuid AND user_id = $2::uuid AND status = 'approved'
	`, communityID, ownerID).Scan(&currentRole)
	if err != nil || currentRole != "owner" {
		return fmt.Errorf("permission denied: only community owner can promote or demote")
	}

	if ownerID == targetUserID {
		return fmt.Errorf("cannot change owner's own role")
	}

	if newRole != "moderator" && newRole != "member" {
		return fmt.Errorf("invalid role: must be moderator or member")
	}

	_, err = r.pool.Exec(ctx, `
		UPDATE community_members
		SET role = $1
		WHERE community_id = $2::uuid AND user_id = $3::uuid AND status = 'approved' AND role != 'owner'
	`, newRole, communityID, targetUserID)
	return err
}

func (r *pgCommunityRepo) CheckMembership(ctx context.Context, communityID, userID string) (bool, string, string, error) {
	var role, status string
	err := r.pool.QueryRow(ctx, `
		SELECT role, status
		FROM community_members
		WHERE community_id = $1::uuid AND user_id = $2::uuid
	`, communityID, userID).Scan(&role, &status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "", "", nil
		}
		return false, "", "", err
	}
	return status == "approved", role, status, nil
}

func (r *pgCommunityRepo) CheckMembershipsBatch(ctx context.Context, userID string, communityIDs []string) ([]string, error) {
	if len(communityIDs) == 0 || userID == "" {
		return []string{}, nil
	}

	rows, err := r.pool.Query(ctx, `
		SELECT community_id::text
		FROM community_members
		WHERE user_id = $1::uuid AND status = 'approved' AND community_id = ANY($2::uuid[])
	`, userID, communityIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var joined []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			joined = append(joined, id)
		}
	}
	return joined, nil
}

func (r *pgCommunityRepo) AdminReviewCommunity(ctx context.Context, communityID, action string) (*CommunityModel, error) {
	if action != "approve" && action != "reject" {
		return nil, fmt.Errorf("invalid action: must be approve or reject")
	}

	newStatus := "approved"
	if action == "reject" {
		newStatus = "rejected"
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var c CommunityModel
	var rulesRaw []byte
	err = tx.QueryRow(ctx, `
		UPDATE communities
		SET status = $1, updated_at = NOW()
		WHERE id = $2::uuid AND status = 'pending'
		RETURNING id::text, name, description, icon_url, banner_url, rules, creator_id::text, status, member_count, created_at
	`, newStatus, communityID).Scan(
		&c.ID, &c.Name, &c.Description, &c.IconURL, &c.BannerURL, &rulesRaw, &c.CreatorID,
		&c.Status, &c.MemberCount, &c.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("update community status: %w", err)
	}
	_ = json.Unmarshal(rulesRaw, &c.Rules)

	if action == "approve" {
		_, err = tx.Exec(ctx, `
			INSERT INTO community_members (community_id, user_id, role, status, joined_at)
			VALUES ($1::uuid, $2::uuid, 'owner', 'approved', NOW())
			ON CONFLICT (community_id, user_id) DO UPDATE SET role = 'owner', status = 'approved'
		`, c.ID, c.CreatorID)
		if err != nil {
			return nil, fmt.Errorf("insert owner: %w", err)
		}
		_, _ = tx.Exec(ctx, `UPDATE communities SET member_count = 1 WHERE id = $1::uuid`, c.ID)
		c.MemberCount = 1
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &c, nil
}

func (r *pgCommunityRepo) ListCategories(ctx context.Context) ([]CategoryModel, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, name FROM community_categories ORDER BY name ASC`)
	if err != nil {
		return nil, err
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

func (r *pgCommunityRepo) CreateCategory(ctx context.Context, name string) (*CategoryModel, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("category name cannot be empty")
	}

	var c CategoryModel
	err := r.pool.QueryRow(ctx, `
		INSERT INTO community_categories (name)
		VALUES ($1)
		RETURNING id::text, name
	`, name).Scan(&c.ID, &c.Name)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *pgCommunityRepo) UpdateCategory(ctx context.Context, id, name string) (*CategoryModel, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("category name cannot be empty")
	}

	var c CategoryModel
	err := r.pool.QueryRow(ctx, `
		UPDATE community_categories
		SET name = $1
		WHERE id = $2::uuid
		RETURNING id::text, name
	`, name, id).Scan(&c.ID, &c.Name)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *pgCommunityRepo) DeleteCategory(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM community_categories WHERE id = $1::uuid`, id)
	return err
}
