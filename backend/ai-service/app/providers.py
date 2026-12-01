import hashlib
import math
import re
from abc import ABC, abstractmethod
from typing import List
import requests

from app.config import EMBEDDING_DIM


class EmbeddingProvider(ABC):
    @abstractmethod
    def embed(self, text: str) -> List[float]:
        pass


class LLMProvider(ABC):
    @abstractmethod
    def generate(self, system_prompt: str, user_prompt: str) -> str:
        pass


class MockEmbeddingProvider(EmbeddingProvider):
    def embed(self, text: str) -> List[float]:
        vec = [0.0] * EMBEDDING_DIM
        tokens = re.findall(r"[a-z0-9]+", (text or "").lower())
        if not tokens:
            return vec
        for tok in tokens:
            digest = hashlib.sha256(tok.encode("utf-8")).digest()
            idx = int.from_bytes(digest[:2], "big") % EMBEDDING_DIM
            sign = 1.0 if digest[2] % 2 == 0 else -1.0
            vec[idx] += sign
        norm = math.sqrt(sum(v * v for v in vec))
        if norm > 0:
            vec = [v / norm for v in vec]
        return vec


class MockLLMProvider(LLMProvider):
    def generate(self, system_prompt: str, user_prompt: str) -> str:
        if "Community Notes" in system_prompt:
            lines = [ln.strip() for ln in user_prompt.splitlines() if ln.strip().startswith("- ")]
            if not lines:
                return "No community notes available."
            joined = " ".join(ln[2:] for ln in lines[:3])
            return f"Community context summary: {joined[:280]}"
        return "Based on the retrieved AY.com posts, here is a summary of the relevant discussion."


class GeminiEmbeddingProvider(EmbeddingProvider):
    def __init__(self, api_key: str, model: str = "gemini-embedding-001"):
        self.api_key = api_key
        self.model = "gemini-embedding-001" if model == "text-embedding-004" else model

    def embed(self, text: str) -> List[float]:
        url = f"https://generativelanguage.googleapis.com/v1beta/models/{self.model}:embedContent?key={self.api_key}"
        payload = {
            "model": f"models/{self.model}",
            "content": {"parts": [{"text": text[:4000]}]},
            "outputDimensionality": EMBEDDING_DIM,
        }
        resp = requests.post(url, json=payload, timeout=15)
        resp.raise_for_status()
        data = resp.json()
        values = data.get("embedding", {}).get("values", [])
        if len(values) != EMBEDDING_DIM:
            raise ValueError(f"unexpected embedding dim: {len(values)}")
        return values


class GeminiLLMProvider(LLMProvider):
    def __init__(self, api_key: str, model: str = "gemini-3-flash-preview"):
        self.api_key = api_key
        self.model = "gemini-3-flash-preview" if model == "gemini-2.5-flash" else model

    def generate(self, system_prompt: str, user_prompt: str) -> str:
        candidates_models = [self.model]
        for fallback in ("gemini-3-flash-preview", "gemini-3.1-flash-lite-preview", "gemini-flash-latest", "gemini-3.8-flash"):
            if fallback not in candidates_models:
                candidates_models.append(fallback)

        payload = {
            "system_instruction": {"parts": [{"text": system_prompt}]},
            "contents": [{"role": "user", "parts": [{"text": user_prompt}]}],
            "generationConfig": {"temperature": 0.2, "maxOutputTokens": 512},
        }
        last_err = None
        for model_name in candidates_models:
            url = f"https://generativelanguage.googleapis.com/v1beta/models/{model_name}:generateContent?key={self.api_key}"
            try:
                resp = requests.post(url, json=payload, timeout=25)
                if resp.status_code in (404, 429, 500, 502, 503):
                    last_err = requests.HTTPError(f"{resp.status_code} for {model_name}", response=resp)
                    continue
                resp.raise_for_status()
                data = resp.json()
                candidates = data.get("candidates", [])
                if not candidates:
                    return ""
                parts = candidates[0].get("content", {}).get("parts", [])
                return "".join(p.get("text", "") for p in parts).strip()
            except requests.RequestException as exc:
                last_err = exc
                continue
        if last_err:
            raise last_err
        return ""
