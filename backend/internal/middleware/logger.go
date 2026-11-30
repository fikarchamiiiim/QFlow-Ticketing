package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// StructuredLogger emits structured slog records including request_id, branch_id, user_id, and latency_ms.
func StructuredLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
		reqID, _ := c.Get(ContextKeyRequestID)

		var branchID string
		var userID string
		if actor, ok := ActorFromContext(c); ok {
			if actor.BranchID != nil {
				branchID = actor.BranchID.String()
			}
			if actor.UserID != nil {
				userID = actor.UserID.String()
			} else if actor.DeviceID != nil {
				userID = actor.DeviceID.String()
			}
		}

		if len(c.Errors) > 0 {
			logger.Error("http_request_error",
				"request_id", reqID,
				"branch_id", branchID,
				"user_id", userID,
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"status", c.Writer.Status(),
				"latency_ms", latencyMs,
				"error", c.Errors.String(),
			)
			return
		}

		logger.Info("http_request",
			"request_id", reqID,
			"branch_id", branchID,
			"user_id", userID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", latencyMs,
		)
	}
}
