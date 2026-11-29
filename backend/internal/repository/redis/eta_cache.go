package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

const etaCachePrefix = "qflow:eta:"

// ETACache implements domain.ETACacheStore using Redis with short TTLs.
type ETACache struct {
	rdb *goredis.Client
}

func NewETACache(rdb *goredis.Client) *ETACache {
	return &ETACache{rdb: rdb}
}

func (c *ETACache) GetETAMetrics(ctx context.Context, branchID, serviceID uuid.UUID, dateKey string) (*domain.ETABaseMetrics, error) {
	key := fmt.Sprintf("%s%s:%s:%s", etaCachePrefix, branchID.String(), serviceID.String(), dateKey)
	raw, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var metrics domain.ETABaseMetrics
	if err := json.Unmarshal([]byte(raw), &metrics); err != nil {
		return nil, nil
	}
	return &metrics, nil
}

func (c *ETACache) SetETAMetrics(ctx context.Context, branchID, serviceID uuid.UUID, dateKey string, metrics *domain.ETABaseMetrics, ttl time.Duration) error {
	key := fmt.Sprintf("%s%s:%s:%s", etaCachePrefix, branchID.String(), serviceID.String(), dateKey)
	payload, err := json.Marshal(metrics)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, payload, ttl).Err()
}
