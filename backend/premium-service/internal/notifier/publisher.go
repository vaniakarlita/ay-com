package notifier

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Publisher struct {
	conn *amqp.Connection
	ch   *amqp.Channel
	mu   sync.Mutex
	log  *slog.Logger
}

func NewPublisher(url string, log *slog.Logger) *Publisher {
	if url == "" {
		return nil
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		log.Warn("premium rabbit dial failed", "error", err)
		return nil
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil
	}
	if _, err := ch.QueueDeclare("email", true, false, false, false, nil); err != nil {
		conn.Close()
		return nil
	}
	return &Publisher{conn: conn, ch: ch, log: log}
}

func (p *Publisher) PublishEmail(ctx context.Context, payload map[string]any) {
	if p == nil || p.ch == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.ch.PublishWithContext(ctx, "", "email", false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Body:         body,
	}); err != nil {
		p.log.Warn("publish email failed", "error", err)
	}
}
