import json
from typing import Any, Dict, List, Set

from app.consumer import handle_embedding_event
from app.providers import MockEmbeddingProvider
from app.service import AIService, AccessChecker, AccessDeniedError


class FakeAccessChecker(AccessChecker):
    def __init__(self, allowed_threads: Set[str]):
        self.allowed_threads = allowed_threads

    def filter_visible_threads(self, viewer_id: str, thread_ids: List[str]) -> Set[str]:
        return {tid for tid in thread_ids if tid in self.allowed_threads}

    def can_view_thread(self, viewer_id: str, thread_id: str) -> bool:
        return thread_id in self.allowed_threads


class SpyLLM:
    def __init__(self):
        self.calls = 0
        self.last_user_prompt = ""

    def generate(self, system_prompt: str, user_prompt: str) -> str:
        self.calls += 1
        self.last_user_prompt = user_prompt
        if "Community Notes" in system_prompt:
            return f"Summary #{self.calls}"
        return "LLM answer based on allowed context."


class InMemoryAIRepo:
    def __init__(self):
        self.embeddings: Dict[str, Dict[str, Any]] = {}
        self.history: Dict[str, List[Dict[str, Any]]] = {}
        self.notes: Dict[str, Dict[str, Any]] = {}
        self.ratings: Dict[str, Dict[str, bool]] = {}
        self.summaries: Dict[str, Dict[str, str]] = {}
        self.seq = 0

    def upsert_thread_embedding(self, thread_id, author_id, community_id, content, embedding):
        self.embeddings[thread_id] = {
            "thread_id": thread_id,
            "author_id": author_id,
            "community_id": community_id,
            "content": content,
            "embedding": embedding,
        }

    def delete_thread_embedding(self, thread_id):
        self.embeddings.pop(thread_id, None)

    def search_embeddings(self, query_embedding, limit=30):
        scored = []
        for item in self.embeddings.values():
            sim = sum(a * b for a, b in zip(query_embedding, item["embedding"]))
            scored.append({**item, "similarity": sim})
        scored.sort(key=lambda x: x["similarity"], reverse=True)
        return scored[:limit]

    def get_chat_history(self, user_id, limit=20):
        return self.history.get(user_id, [])[-limit:]

    def append_chat_message(self, user_id, role, content, sources=None):
        self.history.setdefault(user_id, []).append(
            {"id": str(len(self.history.get(user_id, [])) + 1), "role": role, "content": content, "sources": sources or []}
        )

    def clear_chat_history(self, user_id):
        self.history.pop(user_id, None)

    def add_note(self, thread_id, user_id, content):
        self.seq += 1
        nid = f"note-{self.seq}"
        self.notes[nid] = {"id": nid, "threadId": thread_id, "userId": user_id, "content": content, "createdAt": "2026-11-27T00:00:00Z"}
        self.ratings[nid] = {}
        return self.notes[nid]

    def get_note_thread_id(self, note_id):
        n = self.notes.get(note_id)
        return n["threadId"] if n else None

    def rate_note(self, note_id, user_id, is_helpful):
        self.ratings.setdefault(note_id, {})[user_id] = is_helpful

    def list_notes(self, thread_id, viewer_id=""):
        out = []
        for nid, n in self.notes.items():
            if n["threadId"] == thread_id:
                r_map = self.ratings.get(nid, {})
                out.append({
                    **n,
                    "helpfulCount": sum(1 for v in r_map.values() if v),
                    "notHelpfulCount": sum(1 for v in r_map.values() if not v),
                    "myRating": r_map.get(viewer_id),
                })
        return out

    def get_note_summary(self, thread_id):
        return self.summaries.get(thread_id)

    def upsert_note_summary(self, thread_id, summary, source_hash):
        self.summaries[thread_id] = {"summary": summary, "sourceHash": source_hash}


def test_embedding_consumer_upsert_idempotent_and_delete():
    repo = InMemoryAIRepo()
    embedder = MockEmbeddingProvider()

    evt = json.dumps({
        "type": "thread.created",
        "thread_id": "t1",
        "author_id": "u1",
        "community_id": "",
        "content": "Golang microservices are fast",
    }).encode("utf-8")

    handle_embedding_event(evt, repo, embedder)
    handle_embedding_event(evt, repo, embedder)
    assert len(repo.embeddings) == 1
    assert repo.embeddings["t1"]["content"] == "Golang microservices are fast"

    del_evt = json.dumps({"type": "thread.deleted", "thread_id": "t1"}).encode("utf-8")
    handle_embedding_event(del_evt, repo, embedder)
    assert len(repo.embeddings) == 0


def test_rag_access_filter_before_prompt_and_sources():
    repo = InMemoryAIRepo()
    embedder = MockEmbeddingProvider()
    llm = SpyLLM()

    repo.upsert_thread_embedding("t-public", "u1", "", "Golang concurrency patterns with channels", embedder.embed("Golang concurrency patterns with channels"))
    repo.upsert_thread_embedding("t-private", "u2", "", "Golang secret private thread", embedder.embed("Golang secret private thread"))

    svc = AIService(repo, embedder, llm, FakeAccessChecker({"t-public"}), similarity_threshold=0.1)
    res = svc.answer_question("viewer-1", "Tell me about Golang")

    assert llm.calls == 1
    assert "t-public" in llm.last_user_prompt
    assert "t-private" not in llm.last_user_prompt
    assert len(res["sources"]) == 1
    assert res["sources"][0]["threadId"] == "t-public"


def test_rag_fallback_without_llm_when_below_threshold():
    repo = InMemoryAIRepo()
    embedder = MockEmbeddingProvider()
    llm = SpyLLM()

    repo.upsert_thread_embedding("t1", "u1", "", "Cooking pasta recipe", embedder.embed("Cooking pasta recipe"))
    svc = AIService(repo, embedder, llm, FakeAccessChecker({"t1"}), similarity_threshold=0.95)

    res = svc.answer_question("viewer-1", "Quantum physics")
    assert llm.calls == 0
    assert res["sources"] == []
    assert "No relevant information" in res["answer"]


def test_community_notes_cache_hit_and_invalidation():
    repo = InMemoryAIRepo()
    embedder = MockEmbeddingProvider()
    llm = SpyLLM()
    svc = AIService(repo, embedder, llm, FakeAccessChecker({"t1"}))

    note = svc.add_note("t1", "u1", "Actually this benchmark used outdated flags.")
    res1 = svc.get_notes("t1", "viewer-1")
    assert res1["aiGenerated"] is True
    assert llm.calls == 1

    res2 = svc.get_notes("t1", "viewer-2")
    assert res2["summary"] == res1["summary"]
    assert llm.calls == 1

    svc.rate_note(note["id"], "viewer-2", True)
    res3 = svc.get_notes("t1", "viewer-2")
    assert llm.calls == 2
    assert res3["summary"] != res1["summary"]
