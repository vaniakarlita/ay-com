import json
from typing import Any, Dict, List, Optional

from app.db import get_conn


class PgAIRepository:
    def __init__(self, database_url: str):
        self.database_url = database_url

    def upsert_thread_embedding(
        self,
        thread_id: str,
        author_id: str,
        community_id: str,
        content: str,
        embedding: List[float],
    ) -> None:
        with get_conn(self.database_url) as conn:
            conn.execute(
                """
                INSERT INTO thread_embeddings (thread_id, author_id, community_id, content, embedding, updated_at)
                VALUES (%s, %s, %s, %s, %s, NOW())
                ON CONFLICT (thread_id) DO UPDATE SET
                    author_id = EXCLUDED.author_id,
                    community_id = EXCLUDED.community_id,
                    content = EXCLUDED.content,
                    embedding = EXCLUDED.embedding,
                    updated_at = NOW()
                """,
                (thread_id, author_id, community_id or "", content, embedding),
            )
            conn.commit()

    def delete_thread_embedding(self, thread_id: str) -> None:
        with get_conn(self.database_url) as conn:
            conn.execute("DELETE FROM thread_embeddings WHERE thread_id = %s", (thread_id,))
            conn.commit()

    def search_embeddings(self, query_embedding: List[float], limit: int = 30) -> List[Dict[str, Any]]:
        with get_conn(self.database_url) as conn:
            rows = conn.execute(
                """
                SELECT thread_id, author_id, community_id, content,
                       1 - (embedding <=> %s::vector) AS similarity
                FROM thread_embeddings
                ORDER BY embedding <=> %s::vector ASC
                LIMIT %s
                """,
                (query_embedding, query_embedding, limit),
            ).fetchall()
        return [
            {
                "thread_id": r[0],
                "author_id": r[1],
                "community_id": r[2],
                "content": r[3],
                "similarity": float(r[4] or 0.0),
            }
            for r in rows
        ]

    def get_chat_history(self, user_id: str, limit: int = 20) -> List[Dict[str, Any]]:
        with get_conn(self.database_url) as conn:
            rows = conn.execute(
                """
                SELECT id::text, role, content, sources_json, created_at
                FROM ai_chat_messages
                WHERE user_id = %s
                ORDER BY created_at DESC
                LIMIT %s
                """,
                (user_id, limit),
            ).fetchall()
        rows.reverse()
        return [
            {
                "id": r[0],
                "role": r[1],
                "content": r[2],
                "sources": json.loads(r[3] or "[]"),
                "createdAt": r[4].isoformat(),
            }
            for r in rows
        ]

    def append_chat_message(
        self, user_id: str, role: str, content: str, sources: Optional[List[Dict[str, Any]]] = None
    ) -> None:
        sources_str = json.dumps(sources or [])
        with get_conn(self.database_url) as conn:
            conn.execute(
                """
                INSERT INTO ai_chat_messages (user_id, role, content, sources_json)
                VALUES (%s, %s, %s, %s)
                """,
                (user_id, role, content, sources_str),
            )
            conn.execute(
                """
                DELETE FROM ai_chat_messages
                WHERE user_id = %s
                  AND id NOT IN (
                      SELECT id FROM ai_chat_messages WHERE user_id = %s ORDER BY created_at DESC LIMIT 100
                  )
                """,
                (user_id, user_id),
            )
            conn.commit()

    def clear_chat_history(self, user_id: str) -> None:
        with get_conn(self.database_url) as conn:
            conn.execute("DELETE FROM ai_chat_messages WHERE user_id = %s", (user_id,))
            conn.commit()

    def add_note(self, thread_id: str, user_id: str, content: str) -> Dict[str, Any]:
        with get_conn(self.database_url) as conn:
            row = conn.execute(
                """
                INSERT INTO community_notes (thread_id, user_id, content)
                VALUES (%s, %s, %s)
                RETURNING id::text, thread_id, user_id, content, created_at
                """,
                (thread_id, user_id, content),
            ).fetchone()
            conn.commit()
        return {
            "id": row[0],
            "threadId": row[1],
            "userId": row[2],
            "content": row[3],
            "helpfulCount": 0,
            "notHelpfulCount": 0,
            "myRating": None,
            "createdAt": row[4].isoformat(),
        }

    def get_note_thread_id(self, note_id: str) -> Optional[str]:
        with get_conn(self.database_url) as conn:
            row = conn.execute(
                "SELECT thread_id FROM community_notes WHERE id = %s::uuid",
                (note_id,),
            ).fetchone()
        return row[0] if row else None

    def rate_note(self, note_id: str, user_id: str, is_helpful: bool) -> None:
        with get_conn(self.database_url) as conn:
            conn.execute(
                """
                INSERT INTO note_ratings (note_id, user_id, is_helpful)
                VALUES (%s::uuid, %s, %s)
                ON CONFLICT (note_id, user_id) DO UPDATE SET is_helpful = EXCLUDED.is_helpful
                """,
                (note_id, user_id, is_helpful),
            )
            conn.commit()

    def list_notes(self, thread_id: str, viewer_id: str = "") -> List[Dict[str, Any]]:
        with get_conn(self.database_url) as conn:
            rows = conn.execute(
                """
                SELECT cn.id::text, cn.thread_id, cn.user_id, cn.content, cn.created_at,
                       COALESCE(SUM(CASE WHEN nr.is_helpful THEN 1 ELSE 0 END), 0) AS helpful_count,
                       COALESCE(SUM(CASE WHEN nr.is_helpful = false THEN 1 ELSE 0 END), 0) AS not_helpful_count,
                       (SELECT is_helpful FROM note_ratings WHERE note_id = cn.id AND user_id = %s) AS my_rating
                FROM community_notes cn
                LEFT JOIN note_ratings nr ON nr.note_id = cn.id
                WHERE cn.thread_id = %s
                GROUP BY cn.id
                ORDER BY helpful_count DESC, cn.created_at DESC
                """,
                (viewer_id, thread_id),
            ).fetchall()
        return [
            {
                "id": r[0],
                "threadId": r[1],
                "userId": r[2],
                "content": r[3],
                "createdAt": r[4].isoformat(),
                "helpfulCount": int(r[5]),
                "notHelpfulCount": int(r[6]),
                "myRating": r[7],
            }
            for r in rows
        ]

    def get_note_summary(self, thread_id: str) -> Optional[Dict[str, str]]:
        with get_conn(self.database_url) as conn:
            row = conn.execute(
                "SELECT summary, source_hash FROM note_summaries WHERE thread_id = %s",
                (thread_id,),
            ).fetchone()
        if not row:
            return None
        return {"summary": row[0], "sourceHash": row[1]}

    def upsert_note_summary(self, thread_id: str, summary: str, source_hash: str) -> None:
        with get_conn(self.database_url) as conn:
            conn.execute(
                """
                INSERT INTO note_summaries (thread_id, summary, source_hash, updated_at)
                VALUES (%s, %s, %s, NOW())
                ON CONFLICT (thread_id) DO UPDATE SET
                    summary = EXCLUDED.summary,
                    source_hash = EXCLUDED.source_hash,
                    updated_at = NOW()
                """,
                (thread_id, summary, source_hash),
            )
            conn.commit()
