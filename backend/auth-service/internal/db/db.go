package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	name VARCHAR(100) NOT NULL,
	username VARCHAR(15) NOT NULL UNIQUE,
	email VARCHAR(255) NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	gender VARCHAR(6) NOT NULL CHECK (gender IN ('male', 'female')),
	date_of_birth DATE NOT NULL,
	profile_picture_url TEXT NOT NULL,
	banner_url TEXT NOT NULL,
	security_question TEXT NOT NULL,
	security_answer_hash TEXT NOT NULL,
	newsletter BOOLEAN NOT NULL DEFAULT FALSE,
	is_active BOOLEAN NOT NULL DEFAULT FALSE,
	is_banned BOOLEAN NOT NULL DEFAULT FALSE,
	is_deactivated BOOLEAN NOT NULL DEFAULT FALSE,
	bio TEXT NOT NULL DEFAULT '',
	is_private BOOLEAN NOT NULL DEFAULT FALSE,
	is_verified BOOLEAN NOT NULL DEFAULT FALSE,
	is_admin BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE users ADD COLUMN IF NOT EXISTS bio TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_private BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_admin BOOLEAN NOT NULL DEFAULT FALSE;
`

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	return pool, nil
}

func SeedAdmin(ctx context.Context, pool *pgxpool.Pool, email, username, name, passwordHash string) error {
	if email == "" || passwordHash == "" {
		return nil
	}
	if username == "" {
		username = "admin"
	}
	if name == "" {
		name = "AY Admin"
	}

	query := `
		INSERT INTO users (
			name, username, email, password_hash, gender, date_of_birth,
			profile_picture_url, banner_url, security_question, security_answer_hash,
			is_active, is_admin, is_verified
		) VALUES (
			$1, $2, $3, $4, 'male', '1990-01-01',
			'', '', 'What is your favorite video game?', 'dummy',
			TRUE, TRUE, TRUE
		)
		ON CONFLICT (email) DO UPDATE SET is_admin = TRUE, is_active = TRUE
	`
	_, err := pool.Exec(ctx, query, name, username, email, passwordHash)
	return err
}