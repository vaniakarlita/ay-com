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

type Event struct {
	Type     string  `json:"type"`
	UserID   string  `json:"user_id"`
	ActorID  string  `json:"actor_id"`
	ThreadID *string `json:"thread_id,omitempty"`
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
	conn, err := amqp.Dial(url)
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
