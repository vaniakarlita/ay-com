import os

EMBEDDING_DIM = 768
SIMILARITY_THRESHOLD = 0.30
MAX_QUESTION_LEN = 500
MAX_CONTEXT_ITEMS = 5
MAX_HISTORY_TURNS = 6


class Config:
    def __init__(self):
        self.env = os.getenv("APP_ENV", "development")
        self.port = int(os.getenv("AI_PORT", "5000"))
        self.database_url = os.getenv(
            "AI_DATABASE_URL",
            "postgresql://ai_user:ai_pass@localhost:5440/ai_db",
        )
        self.rabbitmq_url = os.getenv(
            "RABBITMQ_URL",
            "amqp://guest:guest@localhost:5672/",
        )
        self.gemini_api_key = os.getenv("GEMINI_API_KEY", "").strip()
        self.llm_model = os.getenv("GEMINI_LLM_MODEL", "gemini-3-flash-preview")
        self.embedding_model = os.getenv("GEMINI_EMBEDDING_MODEL", "gemini-embedding-001")
        self.internal_secret = os.getenv("AI_INTERNAL_SECRET", "dev-ai-internal-secret")
        self.gateway_url = os.getenv("GATEWAY_INTERNAL_URL", "http://localhost:8080").rstrip("/")
