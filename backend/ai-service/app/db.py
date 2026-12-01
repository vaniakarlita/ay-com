import psycopg
from pgvector.psycopg import register_vector

from app.config import EMBEDDING_DIM

SCHEMA_SQL = f"""
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "vector";

CREATE TABLE IF NOT EXISTS thread_embeddings (
    thread_id VARCHAR(100) PRIMARY KEY,
    author_id VARCHAR(100) NOT NULL,
    community_id VARCHAR(100) NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    embedding vector({EMBEDDING_DIM}) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_te_author ON thread_embeddings(author_id);

CREATE TABLE IF NOT EXISTS community_notes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    thread_id VARCHAR(100) NOT NULL,
    user_id VARCHAR(100) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cn_thread ON community_notes(thread_id, created_at DESC);

CREATE TABLE IF NOT EXISTS note_ratings (
    note_id UUID NOT NULL REFERENCES community_notes(id) ON DELETE CASCADE,
    user_id VARCHAR(100) NOT NULL,
    is_helpful BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (note_id, user_id)
);

CREATE TABLE IF NOT EXISTS note_summaries (
    thread_id VARCHAR(100) PRIMARY KEY,
    summary TEXT NOT NULL,
    source_hash VARCHAR(64) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ai_chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(100) NOT NULL,
    role VARCHAR(20) NOT NULL,
    content TEXT NOT NULL,
    sources_json TEXT NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_acm_user_created ON ai_chat_messages(user_id, created_at DESC);
"""


def get_conn(database_url: str):
    conn = psycopg.connect(database_url)
    register_vector(conn)
    return conn


def init_db(database_url: str):
    with psycopg.connect(database_url) as conn:
        conn.execute(SCHEMA_SQL)
        conn.commit()
