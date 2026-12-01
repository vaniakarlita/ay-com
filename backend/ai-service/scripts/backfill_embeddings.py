import os
import psycopg
from dotenv import load_dotenv

from app.config import Config
from app.db import init_db
from app.providers import GeminiEmbeddingProvider, MockEmbeddingProvider
from app.repository import PgAIRepository


def main():
    load_dotenv()
    cfg = Config()
    init_db(cfg.database_url)
    repo = PgAIRepository(cfg.database_url)

    if cfg.gemini_api_key:
        embedder = GeminiEmbeddingProvider(cfg.gemini_api_key, cfg.embedding_model)
    else:
        embedder = MockEmbeddingProvider()

    thread_db_url = os.getenv(
        "THREAD_DATABASE_URL",
        "postgresql://thread_user:thread_pass@localhost:5434/thread_db",
    )

    with psycopg.connect(thread_db_url) as conn:
        rows = conn.execute(
            """
            SELECT id::text, user_id::text, community_id, content
            FROM threads
            WHERE scheduled_at IS NULL OR scheduled_at <= NOW()
            """
        ).fetchall()

    count = 0
    for tid, uid, cid, content in rows:
        text = (content or "").strip()
        if not text:
            continue
        vec = embedder.embed(text)
        repo.upsert_thread_embedding(tid, uid, cid or "", text, vec)
        count += 1

    print(f"Backfilled {count} thread embeddings.")


if __name__ == "__main__":
    main()
