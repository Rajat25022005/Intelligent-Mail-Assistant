package nexus

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// SocketEnvelope matches services/nexus-ai-worker/internal/consumer/redis_events.go in Nexus-chat.
type SocketEnvelope struct {
	Topic   string `json:"topic"`
	Event   string `json:"event"`
	Payload any    `json:"payload"`
}

// EventPublisher emits real-time mail events onto Nexus-chat's Redis channel ("nexus:events").
type EventPublisher interface {
	Publish(ctx context.Context, topic, event string, payload any) error
	Close() error
}

// NoopPublisher is used in standalone mode when Redis / Nexus-chat is not connected.
type NoopPublisher struct{}

func (NoopPublisher) Publish(_ context.Context, _, _ string, _ any) error { return nil }
func (NoopPublisher) Close() error                                         { return nil }

// RedisPublisher publishes JSON envelopes onto Redis pub/sub for nexus-socket fanout.
type RedisPublisher struct {
	client  *redis.Client
	channel string
}

func NewRedisPublisher(redisURL, channel string) (*RedisPublisher, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if channel == "" {
		channel = "nexus:events"
	}
	return &RedisPublisher{
		client:  redis.NewClient(opts),
		channel: channel,
	}, nil
}

func (p *RedisPublisher) Publish(ctx context.Context, topic, event string, payload any) error {
	raw, err := json.Marshal(SocketEnvelope{
		Topic:   topic,
		Event:   event,
		Payload: payload,
	})
	if err != nil {
		return err
	}
	return p.client.Publish(ctx, p.channel, raw).Err()
}

func (p *RedisPublisher) Close() error {
	return p.client.Close()
}
