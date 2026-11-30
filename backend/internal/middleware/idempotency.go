package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

const (
	idempotencyResultTTL = 60 * time.Second
	idempotencyLockTTL   = 10 * time.Second
)

type bodyCaptureWriter struct {
	gin.ResponseWriter
	body bytes.Buffer
}

func (w *bodyCaptureWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyCaptureWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// IdempotencyMiddleware caches responses for Idempotency-Key headers in Redis (TTL 60s).
func IdempotencyMiddleware(store domain.IdempotencyStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		if store == nil {
			c.Next()
			return
		}

		rawKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if rawKey == "" {
			c.Next()
			return
		}

		actorScope := actorIdentifier(c)
		scopedKey := buildScopedIdemKey(actorScope, c.Request.Method, c.Request.URL.Path, rawKey)
		ctx := c.Request.Context()

		if cached, err := store.Get(ctx, scopedKey); err == nil && cached != nil {
			replayCached(c, cached)
			return
		}

		lockToken := uuid.NewString()
		acquired, err := store.AcquireLock(ctx, scopedKey, lockToken, idempotencyLockTTL)
		if err != nil {
			// Degrade gracefully if Redis fails unexpectedly.
			c.Next()
			return
		}
		if !acquired {
			for range 5 {
				select {
				case <-ctx.Done():
					c.AbortWithStatus(http.StatusRequestTimeout)
					return
				case <-time.After(40 * time.Millisecond):
				}
				if cached, err := store.Get(ctx, scopedKey); err == nil && cached != nil {
					replayCached(c, cached)
					return
				}
			}
			abortError(c, http.StatusConflict, domain.ErrConflict("duplicate request with Idempotency-Key is currently in progress", nil))
			return
		}
		defer func() {
			relCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = store.ReleaseLock(relCtx, scopedKey, lockToken)
		}()

		capture := &bodyCaptureWriter{ResponseWriter: c.Writer}
		c.Writer = capture

		c.Next()

		status := capture.Status()
		if isCacheableIdempotencyStatus(status) {
			_ = store.Save(ctx, scopedKey, domain.CachedHTTPResponse{
				StatusCode: status,
				Body:       capture.body.String(),
			}, idempotencyResultTTL)
		}
	}
}

func isCacheableIdempotencyStatus(status int) bool {
	if status >= 200 && status < 300 {
		return true
	}
	return status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
}

func actorIdentifier(c *gin.Context) string {
	if actor, ok := ActorFromContext(c); ok && actor != nil {
		if actor.DeviceID != nil {
			return "dev:" + actor.DeviceID.String()
		}
		if actor.UserID != nil {
			return "usr:" + actor.UserID.String()
		}
	}
	return "ip:" + c.ClientIP()
}

func replayCached(c *gin.Context, cached *domain.CachedHTTPResponse) {
	c.Header("X-Idempotency-Replayed", "true")
	c.Data(cached.StatusCode, "application/json; charset=utf-8", []byte(cached.Body))
	c.Abort()
}

func buildScopedIdemKey(actorScope, method, path, rawKey string) string {
	sum := sha256.Sum256([]byte(actorScope + ":" + method + ":" + path + ":" + rawKey))
	return hex.EncodeToString(sum[:])
}
