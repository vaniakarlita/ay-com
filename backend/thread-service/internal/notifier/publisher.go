package notifier

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const QueueName = "notifications"
const EmbeddingQueueName = "ai_embeddings"

type Event struct {
	Type     string  `json:"type"`
	UserID   string  `json:"user_id"`
	ActorID  string  `json:"actor_id"`
	ThreadID *string `json:"thread_id,omitempty"`
}

type ThreadEmbeddingEvent struct {
	Type        string `json:"type"`
	ThreadID    string `json:"thread_id"`
	AuthorID    string `json:"author_id,omitempty"`
	CommunityID string `json:"community_id,omitempty"`
	Content     string `json:"content,omitempty"`
}

type Publisher struct {
	conn   *amqp.Connection
	ch     *amqp.Channel
	logger *slog.Logger
	mu     sync.Mutex
}

func NewPublisher(url string, logger *slog.Logger) *Publisher {
	if url == "" {
		return &Publisher{logger: logger}
	}
	var conn *amqp.Connection
	var err error
	for attempt := 0; attempt < 10; attempt++ {
		conn, err = amqp.Dial(url)
		if err == nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		logger.Warn("connect to rabbitmq for notifications failed", "error", err)
		return &Publisher{logger: logger}
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		logger.Warn("open rabbitmq channel failed", "error", err)
		return &Publisher{logger: logger}
	}
	if _, err := ch.QueueDeclare(QueueName, true, false, false, false, nil); err != nil {
		conn.Close()
		logger.Warn("declare notifications queue failed", "error", err)
		return &Publisher{logger: logger}
	}
	if _, err := ch.QueueDeclare(EmbeddingQueueName, true, false, false, false, nil); err != nil {
		conn.Close()
		logger.Warn("declare ai_embeddings queue failed", "error", err)
		return &Publisher{logger: logger}
	}
	return &Publisher{conn: conn, ch: ch, logger: logger}
}

func (p *Publisher) Publish(ctx context.Context, evt Event) {
	if p == nil || p.ch == nil {
		return
	}
	go func() {
		body, err := json.Marshal(evt)
		if err != nil {
			p.logger.Error("marshal notification event failed", "error", err)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		pubCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := p.ch.PublishWithContext(pubCtx, "", QueueName, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
			Body:         body,
		}); err != nil {
			p.logger.Error("publish notification event failed", "error", err, "type", evt.Type)
		}
	}()
}

func (p *Publisher) PublishThreadEmbedding(evt ThreadEmbeddingEvent) {
	if p == nil || p.ch == nil {
		return
	}
	go func() {
		body, err := json.Marshal(evt)
		if err != nil {
			p.logger.Error("marshal embedding event failed", "error", err)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		pubCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := p.ch.PublishWithContext(pubCtx, "", EmbeddingQueueName, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
			Body:         body,
		}); err != nil {
			p.logger.Error("publish embedding event failed", "error", err, "type", evt.Type)
		}
	}()
}
