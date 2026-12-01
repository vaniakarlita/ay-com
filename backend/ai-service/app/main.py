import hmac
import logging
import os
import threading
import time
from collections import defaultdict
from flask import Flask, jsonify, request
from dotenv import load_dotenv

from app.config import Config
from app.consumer import start_consumer_thread
from app.db import init_db
from app.providers import (
    GeminiEmbeddingProvider,
    GeminiLLMProvider,
    MockEmbeddingProvider,
    MockLLMProvider,
)
from app.repository import PgAIRepository
from app.service import AIService, AccessDeniedError, GatewayAccessChecker, ValidationError

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
log = logging.getLogger("ai.main")


class RateLimiter:
    def __init__(self, max_requests: int = 15, window_sec: int = 60):
        self.max_requests = max_requests
        self.window_sec = window_sec
        self._hits = defaultdict(list)
        self._lock = threading.Lock()

    def allow(self, user_id: str) -> bool:
        now = time.time()
        with self._lock:
            recent = [t for t in self._hits[user_id] if now - t < self.window_sec]
            if len(recent) >= self.max_requests:
                self._hits[user_id] = recent
                return False
            recent.append(now)
            self._hits[user_id] = recent
            return True


def create_app(cfg: Config) -> Flask:
    app = Flask(__name__)
    repo = PgAIRepository(cfg.database_url)

    has_real_gemini_key = bool(cfg.gemini_api_key) and not cfg.gemini_api_key.startswith("your_")
    if has_real_gemini_key:
        embedder = GeminiEmbeddingProvider(cfg.gemini_api_key, cfg.embedding_model)
        llm = GeminiLLMProvider(cfg.gemini_api_key, cfg.llm_model)
        log.info("ai-service using Gemini providers")
    else:
        embedder = MockEmbeddingProvider()
        llm = MockLLMProvider()
        log.warning("GEMINI_API_KEY not configured; using mock AI providers")

    access = GatewayAccessChecker(cfg.gateway_url, cfg.internal_secret)
    svc = AIService(repo, embedder, llm, access)
    limiter = RateLimiter(max_requests=15, window_sec=60)

    def check_internal_auth():
        provided = request.headers.get("X-Internal-Secret", "")
        if not provided or not hmac.compare_digest(provided, cfg.internal_secret):
            return jsonify({"error": "forbidden"}), 403
        return None

    @app.get("/health")
    def health():
        return jsonify({"status": "ok"})

    @app.post("/chat")
    def chat():
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        body = request.get_json(silent=True) or {}
        user_id = (body.get("userId") or "").strip()
        question = body.get("question") or ""
        if not user_id:
            return jsonify({"error": "userId is required"}), 400
        if not limiter.allow(user_id):
            return jsonify({"error": "rate limit exceeded, please wait a moment"}), 429
        try:
            res = svc.answer_question(user_id, question)
            return jsonify(res)
        except ValidationError as exc:
            return jsonify({"error": str(exc)}), 400
        except Exception as exc:
            log.error("chat failed: %s", exc)
            return jsonify({"error": "ai service failed to generate answer"}), 502

    @app.get("/chat/history")
    def chat_history():
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        user_id = (request.args.get("userId") or "").strip()
        if not user_id:
            return jsonify({"error": "userId is required"}), 400
        return jsonify({"messages": svc.get_chat_history(user_id)})

    @app.delete("/chat/history")
    def clear_history():
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        user_id = (request.args.get("userId") or "").strip()
        if not user_id:
            return jsonify({"error": "userId is required"}), 400
        svc.clear_chat_history(user_id)
        return jsonify({"success": True})

    @app.get("/notes/<thread_id>")
    def get_notes(thread_id: str):
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        viewer_id = (request.args.get("viewerId") or "").strip()
        try:
            return jsonify(svc.get_notes(thread_id, viewer_id))
        except AccessDeniedError as exc:
            return jsonify({"error": str(exc)}), 403
        except Exception as exc:
            log.error("get_notes failed: %s", exc)
            return jsonify({"error": "failed to load community notes"}), 502

    @app.post("/notes/<thread_id>")
    def add_note(thread_id: str):
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        body = request.get_json(silent=True) or {}
        user_id = (body.get("userId") or "").strip()
        content = body.get("content") or ""
        if not user_id:
            return jsonify({"error": "userId is required"}), 400
        try:
            note = svc.add_note(thread_id, user_id, content)
            return jsonify({"note": note}), 201
        except ValidationError as exc:
            return jsonify({"error": str(exc)}), 400
        except AccessDeniedError as exc:
            return jsonify({"error": str(exc)}), 403

    @app.post("/notes/<note_id>/rate")
    def rate_note(note_id: str):
        auth_err = check_internal_auth()
        if auth_err:
            return auth_err
        body = request.get_json(silent=True) or {}
        user_id = (body.get("userId") or "").strip()
        is_helpful = body.get("isHelpful")
        if not user_id or is_helpful is None:
            return jsonify({"error": "userId and isHelpful are required"}), 400
        try:
            svc.rate_note(note_id, user_id, bool(is_helpful))
            return jsonify({"success": True})
        except ValidationError as exc:
            return jsonify({"error": str(exc)}), 404
        except AccessDeniedError as exc:
            return jsonify({"error": str(exc)}), 403

    return app, repo, embedder


if __name__ == "__main__":
    load_dotenv()
    cfg = Config()
    init_db(cfg.database_url)
    app, repo, embedder = create_app(cfg)
    start_consumer_thread(cfg.rabbitmq_url, repo, embedder)
    app.run(host="0.0.0.0", port=cfg.port)
