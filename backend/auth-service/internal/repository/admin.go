package repository

import (
	"context"
	"time"
)

type AdminUserModel struct {
	ID                string
	Name              string
	Username          string
	Email             string
	ProfilePictureURL string
	IsActive          bool
	IsBanned          bool
	IsDeactivated     bool
	IsAdmin           bool
	IsVerified        bool
	Newsletter        bool
	CreatedAt         time.Time
}

func (r *UserRepository) AdminListUsers(ctx context.Context, query string, limit, offset int) ([]AdminUserModel, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}

	searchPattern := "%" + query + "%"
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM users
		WHERE name ILIKE $1 OR username ILIKE $1 OR email ILIKE $1
	`, searchPattern).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, name, username, email, profile_picture_url, is_active, is_banned, is_deactivated, is_admin, is_verified, newsletter, created_at
		FROM users
		WHERE name ILIKE $1 OR username ILIKE $1 OR email ILIKE $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, searchPattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []AdminUserModel
	for rows.Next() {
		var u AdminUserModel
		if err := rows.Scan(
			&u.ID, &u.Name, &u.Username, &u.Email, &u.ProfilePictureURL,
			&u.IsActive, &u.IsBanned, &u.IsDeactivated, &u.IsAdmin, &u.IsVerified,
			&u.Newsletter, &u.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}

	return users, total, nil
}

func (r *UserRepository) AdminSetBan(ctx context.Context, userID string, ban bool) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET is_banned = $1 WHERE id = $2`, ban, userID)
	return err
}

func (r *UserRepository) SetVerified(ctx context.Context, userID string, verified bool) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET is_verified = $1 WHERE id = $2`, verified, userID)
	return err
}
