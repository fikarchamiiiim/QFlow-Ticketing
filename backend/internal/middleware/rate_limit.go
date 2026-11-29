package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/qflow/backend/internal/domain"
)

// RateLimitMiddleware enforces a fixed-window request quota per authenticated actor or client IP.
func RateLimitMiddleware(store domain.RateLimiterStore, scope string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if store == nil || limit <= 0 {
			c.Next()
			return
		}

		identifier := c.ClientIP()
		if actor, ok := ActorFromContext(c); ok && actor != nil {
			if actor.DeviceID != nil {
				identifier = "dev:" + actor.DeviceID.String()
			} else if actor.UserID != nil {
				identifier = "usr:" + actor.UserID.String()
			}
		}

		key := scope + ":" + identifier
		allowed, retryAfter, err := store.Allow(c.Request.Context(), key, limit, window)
		if err != nil {
			// Fail-open if Redis has a transient error so core queue traffic stays available.
			c.Next()
			return
		}
		if !allowed {
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			abortError(c, http.StatusTooManyRequests, domain.NewAppError(
				domain.ErrCodeRateLimited,
				"rate limit exceeded, please retry later",
				map[string]any{
					"scope":               scope,
					"retry_after_seconds": retryAfter,
				},
			))
			return
		}
		c.Next()
	}
}
