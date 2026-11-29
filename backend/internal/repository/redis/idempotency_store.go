package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/qflow/backend/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

const (
	idemKeyPrefix  = "qflow:idem:"
	idemLockPrefix = "qflow:idem:lock:"
)

// IdempotencyStore implements domain.IdempotencyStore using Redis.
type IdempotencyStore struct {
	rdb *goredis.Client
}

func NewIdempotencyStore(rdb *goredis.Client) *IdempotencyStore {
	return &IdempotencyStore{rdb: rdb}
}

func (s *IdempotencyStore) Get(ctx context.Context, key string) (*domain.CachedHTTPResponse, error) {
	raw, err := s.rdb.Get(ctx, idemKeyPrefix+key).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cached domain.CachedHTTPResponse
	if err := json.Unmarshal([]byte(raw), &cached); err != nil {
		return nil, nil
	}
	return &cached, nil
}

func (s *IdempotencyStore) AcquireLock(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return s.rdb.SetNX(ctx, idemLockPrefix+key, "1", ttl).Result()
}

func (s *IdempotencyStore) Save(ctx context.Context, key string, resp domain.CachedHTTPResponse, ttl time.Duration) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, idemKeyPrefix+key, payload, ttl).Err()
}

func (s *IdempotencyStore) ReleaseLock(ctx context.Context, key string) error {
	return s.rdb.Del(ctx, idemLockPrefix+key).Err()
}
