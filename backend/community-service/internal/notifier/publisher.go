package notifier

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const QueueNotifications = "notifications"
const QueueEmail = "email"

type Event struct {
	Type     string  `json:"type"`
	UserID   string  `json:"user_id"`
	ActorID  string  `json:"actor_id"`
	ThreadID *string `json:"thread_id,omitempty"`
}

type EmailEvent struct {
	Type    string `json:"type"`
	To      string `json:"to"`
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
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
		logger.Warn("connect to rabbitmq failed", "error", err)
		return &Publisher{logger: logger}
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		logger.Warn("open rabbitmq channel failed", "error", err)
		return &Publisher{logger: logger}
	}
	_, _ = ch.QueueDeclare(QueueNotifications, true, false, false, false, nil)
	_, _ = ch.QueueDeclare(QueueEmail, true, false, false, false, nil)
	return &Publisher{conn: conn, ch: ch, logger: logger}
}

func (p *Publisher) PublishNotification(ctx context.Context, evt Event) {
	if p == nil || p.ch == nil {
		return
	}
	go func() {
		body, err := json.Marshal(evt)
		if err != nil {
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		pubCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = p.ch.PublishWithContext(pubCtx, "", QueueNotifications, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
			Body:         body,
		})
	}()
}

func (p *Publisher) PublishEmail(ctx context.Context, evt EmailEvent) {
	if p == nil || p.ch == nil {
		return
	}
	go func() {
		body, err := json.Marshal(evt)
		if err != nil {
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		pubCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = p.ch.PublishWithContext(pubCtx, "", QueueEmail, false, false, amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
			Body:         body,
		})
	}()
}
