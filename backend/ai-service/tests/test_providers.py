import math
from app.config import EMBEDDING_DIM
from app.providers import MockEmbeddingProvider, MockLLMProvider


def test_mock_embedding_dimension_and_similarity():
    emb = MockEmbeddingProvider()
    v1 = emb.embed("golang microservices and pgvector")
    v2 = emb.embed("golang microservices")
    assert len(v1) == EMBEDDING_DIM
    dot = sum(a * b for a, b in zip(v1, v2))
    assert dot > 0.5
    norm = math.sqrt(sum(a * a for a in v1))
    assert abs(norm - 1.0) < 1e-6


def test_mock_llm_generation():
    llm = MockLLMProvider()
    ans = llm.generate("You are a helpful assistant.", "Hello")
    assert len(ans) > 0
