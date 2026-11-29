package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/qflow/backend/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

const wsTicketKeyPrefix = "qflow:ws:ticket:"

// WSTicketStore manages single-use short-lived WebSocket handshake tickets in Redis.
type WSTicketStore struct {
	rdb *goredis.Client
}

func NewWSTicketStore(rdb *goredis.Client) *WSTicketStore {
	return &WSTicketStore{rdb: rdb}
}

func (s *WSTicketStore) Save(ctx context.Context, ticket string, payload domain.WSTicketPayload, ttl time.Duration) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, wsTicketKeyPrefix+ticket, raw, ttl).Err()
}

func (s *WSTicketStore) Consume(ctx context.Context, ticket string) (*domain.WSTicketPayload, error) {
	raw, err := s.rdb.GetDel(ctx, wsTicketKeyPrefix+ticket).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, domain.ErrUnauthorized("invalid or expired websocket ticket")
	}
	if err != nil {
		return nil, err
	}
	var payload domain.WSTicketPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, domain.ErrUnauthorized("corrupted websocket ticket payload")
	}
	return &payload, nil
}
