# AY.com

Full-stack social media platform built with Svelte 5, TypeScript, Go microservices (gRPC), Flask AI service (pgvector + Gemini), PostgreSQL, Redis, RabbitMQ, and Stripe Test Mode.

## Architecture & Database Design

Each backend domain runs as an independent microservice with its own PostgreSQL database (`database-per-service`), communicating synchronously over gRPC and asynchronously via RabbitMQ and Redis Pub/Sub:

- **`gateway` (HTTP/WS, `:8080`)**: JWT verification, rate limiting, CORS, Swagger/OpenAPI docs (`/docs`), Supabase media uploads, WebSocket relay (`/ws/notifications`, `/ws/messages`).
- **`auth-service` (`:50051` / `auth-db :5433`)**: Registration, email verification, login/refresh tokens, Google OAuth, password reset, admin user management & newsletter subscriber list.
- **`thread-service` (`:50052` / `thread-db :5434`)**: Threads, replies, media attachments, polls, hashtags, categories, likes, reposts, bookmarks, pins, search.
- **`user-service` (`:50053` / `user-db :5435`)**: Follows, blocks, reports, notification preferences, user search.
- **`notification-service` (`:50054`, HTTP `:8084` / `notification-db :5436`)**: RabbitMQ notification & email consumers, SMTP delivery (Mailpit in dev), unread counts & Redis Pub/Sub push.
- **`community-service` (`:50055` / `community-db :5437`)**: Community creation/approval, join requests, roles (`owner`/`moderator`/`member`), community categories.
- **`message-service` (`:50056` / `message-db :5438`)**: Personal & group chats, Redis WebSocket tickets, per-user chat history clearing (`cleared_at`), 1-minute server-enforced unsend, shared threads.
- **`premium-service` (`:50057` / `premium-db :5439`)**: Encrypted National ID (AES-256-GCM), Stripe test-mode checkout & webhook sync, periodic expiration worker.
- **`ai-service` (Flask `:5000` / `ai-db :5440` `pgvector`)**: RabbitMQ thread embedding sync, access-filtered RAG chat (`/api/ai/chat`), Community Notes summarization & helpfulness rating.

## Port Table

| Service | Host Port | Protocol |
|---|---|---|
| `frontend` (Nginx SPA) | `5173` | HTTP |
| `gateway` | `8080` | HTTP / WS |
| `mailpit` UI / SMTP | `8025` / `1025` | HTTP / SMTP |
| `rabbitmq` AMQP / UI | `5672` / `15672` | AMQP / HTTP |
| `redis` | `6379` | Redis |
| `auth-db` .. `ai-db` | `5433` .. `5440` | PostgreSQL |

## Running with Docker Compose

1. Copy `.env.example` to `.env` and fill in your secrets:
   ```bash
   cp .env.example .env
   ```
2. Build and start the entire stack:
   ```bash
   docker compose up --build -d
   ```
3. Open `http://localhost:5173` in your browser (`http://localhost:8080/docs` for API docs, `http://localhost:8025` for Mailpit emails).

## Required Environment Variables (`.env`)

- `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET`
- `ADMIN_EMAIL`, `ADMIN_PASSWORD` (used by `auth-service` on startup to seed/ensure the admin account)
- `ALLOWED_ORIGIN`, `VITE_API_URL`
- `SUPABASE_URL`, `SUPABASE_SERVICE_KEY`, `SUPABASE_BUCKET`
- `PREMIUM_ENCRYPTION_KEY` (32-byte / 64-hex AES-256-GCM key for encrypting National ID numbers)
- `STRIPE_SECRET_KEY` (Stripe **test mode** `sk_test_...`; `sk_live_` is rejected), `STRIPE_WEBHOOK_SECRET`, `STRIPE_MONTHLY_PRICE_ID`, `STRIPE_YEARLY_PRICE_ID`
- `GEMINI_API_KEY`, `GEMINI_LLM_MODEL`, `GEMINI_EMBEDDING_MODEL`, `AI_INTERNAL_SECRET`

## Local Stripe Webhook Forwarding

```bash
stripe listen --forward-to localhost:8080/api/premium/webhook
```
Copy the printed `whsec_...` signing secret into `STRIPE_WEBHOOK_SECRET`.

## Frontend ESLint Note

`frontend/eslint.config.js` is currently a temporary ESLint v9 flat config for Svelte 5 + TypeScript; replace it directly with AY's official `eslint.config.js` when provided. Run `npm run lint`, `npm run check`, and `npm run build` inside `frontend/`.
