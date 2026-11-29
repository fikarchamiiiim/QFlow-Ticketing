package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

const (
	branchChannelPrefix  = "qflow:ws:branch:"
	journeyChannelPrefix = "qflow:ws:journey:"
)

type pubSubMessage struct {
	Rooms []string             `json:"rooms"`
	Event domain.EventEnvelope `json:"event"`
}

// RedisBridge synchronizes WebSocket broadcasts across horizontally scaled backend instances via Redis Pub/Sub.
type RedisBridge struct {
	rdb    *goredis.Client
	hub    *Hub
	logger *slog.Logger
}

func NewRedisBridge(rdb *goredis.Client, hub *Hub, logger *slog.Logger) *RedisBridge {
	if logger == nil {
		logger = slog.Default()
	}
	return &RedisBridge{
		rdb:    rdb,
		hub:    hub,
		logger: logger,
	}
}

func (b *RedisBridge) PublishBranchEvent(ctx context.Context, branchID uuid.UUID, rooms []string, event domain.EventEnvelope) error {
	payload, err := json.Marshal(pubSubMessage{
		Rooms: rooms,
		Event: event,
	})
	if err != nil {
		return err
	}
	return b.rdb.Publish(ctx, branchChannelPrefix+branchID.String(), payload).Err()
}

func (b *RedisBridge) PublishJourneyEvent(ctx context.Context, trackingToken string, event domain.EventEnvelope) error {
	payload, err := json.Marshal(pubSubMessage{
		Rooms: []string{JourneyRoom(trackingToken)},
		Event: event,
	})
	if err != nil {
		return err
	}
	return b.rdb.Publish(ctx, journeyChannelPrefix+trackingToken, payload).Err()
}

// Start subscribes to branch and journey Redis Pub/Sub channels and forwards events to the local Hub.
func (b *RedisBridge) Start(ctx context.Context) (func() error, error) {
	pubsub := b.rdb.PSubscribe(ctx, branchChannelPrefix+"*", journeyChannelPrefix+"*")
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, err
	}

	var mu sync.Mutex
	current := pubsub

	go func() {
		for {
			mu.Lock()
			ps := current
			mu.Unlock()
			ch := ps.Channel()

			closedUnexpectedly := false
			for !closedUnexpectedly {
				select {
				case <-ctx.Done():
					_ = ps.Close()
					return
				case msg, ok := <-ch:
					if !ok {
						closedUnexpectedly = true
						break
					}
					var envelope pubSubMessage
					if err := json.Unmarshal([]byte(msg.Payload), &envelope); err != nil {
						b.logger.Warn("failed to unmarshal ws pubsub message", "error", err)
						continue
					}
					rawEvent, err := json.Marshal(envelope.Event)
					if err != nil {
						continue
					}
					for _, room := range envelope.Rooms {
						b.hub.BroadcastToRoom(room, rawEvent)
					}
				}
			}

			_ = ps.Close()
			if ctx.Err() != nil {
				return
			}
			b.logger.Warn("ws redis pubsub channel closed unexpectedly; reconnecting")
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				next := b.rdb.PSubscribe(ctx, branchChannelPrefix+"*", journeyChannelPrefix+"*")
				if _, err := next.Receive(ctx); err != nil {
					_ = next.Close()
					b.logger.Warn("ws redis pubsub reconnect failed", "error", err)
					continue
				}
				mu.Lock()
				current = next
				mu.Unlock()
				break
			}
		}
	}()

	return func() error {
		mu.Lock()
		ps := current
		mu.Unlock()
		return ps.Close()
	}, nil
}
