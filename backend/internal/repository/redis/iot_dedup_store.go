package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const iotDedupPrefix = "qflow:iot:dedup:"

// IoTDedupStore deduplicates MQTT button/command events using Redis SETNX (TTL 15s).
type IoTDedupStore struct {
	rdb *goredis.Client
}

func NewIoTDedupStore(rdb *goredis.Client) *IoTDedupStore {
	return &IoTDedupStore{rdb: rdb}
}

// CheckAndMark returns true if this (deviceUID, eventID) has not been processed within the dedup window.
func (s *IoTDedupStore) CheckAndMark(ctx context.Context, deviceUID, eventID string) (bool, error) {
	key := fmt.Sprintf("%s%s:%s", iotDedupPrefix, deviceUID, eventID)
	return s.rdb.SetNX(ctx, key, "1", 15*time.Second).Result()
}
