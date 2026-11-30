package redis

import (
	"context"
	"fmt"
	"math"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const rateLimitPrefix = "qflow:rl:"

var rateLimitScript = goredis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 or redis.call("TTL", KEYS[1]) < 0 then
	redis.call("EXPIRE", KEYS[1], tonumber(ARGV[1]))
end
local ttl = redis.call("TTL", KEYS[1])
return {current, ttl}
`)

// RateLimiter implements domain.RateLimiterStore using atomic Redis INCR + EXPIRE.
type RateLimiter struct {
	rdb *goredis.Client
}

func NewRateLimiter(rdb *goredis.Client) *RateLimiter {
	return &RateLimiter{rdb: rdb}
}

func (r *RateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, int, error) {
	if limit <= 0 {
		return true, 0, nil
	}
	windowSec := int(math.Ceil(window.Seconds()))
	if windowSec < 1 {
		windowSec = 1
	}

	res, err := rateLimitScript.Run(ctx, r.rdb, []string{rateLimitPrefix + key}, windowSec).Slice()
	if err != nil {
		return true, 0, fmt.Errorf("rate limit script: %w", err)
	}
	if len(res) < 2 {
		return true, 0, nil
	}

	count, _ := res[0].(int64)
	ttl, _ := res[1].(int64)
	if ttl < 1 {
		ttl = int64(windowSec)
	}
	if int(count) > limit {
		return false, int(ttl), nil
	}
	return true, 0, nil
}
