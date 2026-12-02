package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS threads (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    author_name VARCHAR(255) NOT NULL,
    author_username VARCHAR(100) NOT NULL,
    author_avatar_url TEXT NOT NULL DEFAULT '',
    author_is_verified BOOLEAN NOT NULL DEFAULT false,
    content TEXT NOT NULL,
    reply_permission VARCHAR(50) NOT NULL DEFAULT 'everyone',
    view_permission VARCHAR(50) NOT NULL DEFAULT 'everyone',
    community_id VARCHAR(100) NOT NULL DEFAULT '',
    community_name VARCHAR(255) NOT NULL DEFAULT '',
    is_ad BOOLEAN NOT NULL DEFAULT false,
    parent_id UUID REFERENCES threads(id) ON DELETE CASCADE,
    pinned_at TIMESTAMPTZ,
    scheduled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE threads ADD COLUMN IF NOT EXISTS parent_id UUID REFERENCES threads(id) ON DELETE CASCADE;
ALTER TABLE threads ADD COLUMN IF NOT EXISTS pinned_at TIMESTAMPTZ;
ALTER TABLE threads ADD COLUMN IF NOT EXISTS view_permission VARCHAR(50) NOT NULL DEFAULT 'everyone';

CREATE INDEX IF NOT EXISTS idx_threads_created_at ON threads(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_threads_user_id ON threads(user_id);
CREATE INDEX IF NOT EXISTS idx_threads_is_ad ON threads(is_ad);
CREATE INDEX IF NOT EXISTS idx_threads_parent_id ON threads(parent_id);
CREATE INDEX IF NOT EXISTS idx_threads_author_published ON threads(user_id, created_at DESC, id DESC) WHERE parent_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_threads_author_replies ON threads(user_id, created_at DESC, id DESC) WHERE parent_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_threads_community_id ON threads(community_id) WHERE community_id != '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_threads_user_pinned_post ON threads(user_id) WHERE pinned_at IS NOT NULL AND parent_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_threads_user_pinned_reply ON threads(user_id) WHERE pinned_at IS NOT NULL AND parent_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS thread_categories (
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    category_name VARCHAR(100) NOT NULL,
    PRIMARY KEY (thread_id, category_name)
);

CREATE TABLE IF NOT EXISTS hashtags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tag VARCHAR(100) NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS thread_hashtags (
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    hashtag VARCHAR(100) NOT NULL,
    PRIMARY KEY (thread_id, hashtag)
);

CREATE INDEX IF NOT EXISTS idx_thread_hashtags_tag ON thread_hashtags(hashtag);
CREATE INDEX IF NOT EXISTS idx_thread_hashtags_thread_id ON thread_hashtags(thread_id);

CREATE TABLE IF NOT EXISTS likes (
    user_id UUID NOT NULL,
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, thread_id)
);

CREATE INDEX IF NOT EXISTS idx_likes_thread_id ON likes(thread_id);

CREATE TABLE IF NOT EXISTS reposts (
    user_id UUID NOT NULL,
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, thread_id)
);

CREATE INDEX IF NOT EXISTS idx_reposts_thread_id ON reposts(thread_id);
CREATE INDEX IF NOT EXISTS idx_reposts_created_at ON reposts(created_at DESC);

CREATE TABLE IF NOT EXISTS bookmarks (
    user_id UUID NOT NULL,
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, thread_id)
);

CREATE INDEX IF NOT EXISTS idx_bookmarks_user_id ON bookmarks(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS thread_media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    thread_id UUID NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    media_type VARCHAR(20) NOT NULL DEFAULT 'image',
    position INT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_thread_media_thread_id ON thread_media(thread_id, position);

CREATE TABLE IF NOT EXISTS thread_polls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    thread_id UUID NOT NULL UNIQUE REFERENCES threads(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS poll_options (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    poll_id UUID NOT NULL REFERENCES thread_polls(id) ON DELETE CASCADE,
    option_text VARCHAR(100) NOT NULL,
    position INT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_poll_options_poll_id ON poll_options(poll_id, position);

CREATE TABLE IF NOT EXISTS poll_votes (
    poll_id UUID NOT NULL REFERENCES thread_polls(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    option_id UUID NOT NULL REFERENCES poll_options(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (poll_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_poll_votes_option_id ON poll_votes(option_id);

INSERT INTO categories (name) VALUES 
    ('Technology'),
    ('Gaming'),
    ('Sports'),
    ('Entertainment'),
    ('News'),
    ('Art & Design')
ON CONFLICT (name) DO NOTHING;

INSERT INTO threads (
    id, user_id, author_name, author_username, author_avatar_url, author_is_verified,
    content, reply_permission, is_ad
) VALUES (
    'a0000000-0000-0000-0000-000000000001',
    'a0000000-0000-0000-0000-000000000001',
    'AY.com',
    'aycom',
    '',
    true,
    'Upgrade to AY.com Premium to get a blue checkmark and stand out in the conversation! #AYPremium',
    'everyone',
    true
) ON CONFLICT (id) DO NOTHING;
`

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg.MaxConns = 15
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("new pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}

	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return pool, nil
}
