package middleware

import (
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

// ParseAllowedOrigins reads CORS_ALLOWED_ORIGINS with local dev defaults.
func ParseAllowedOrigins() []string {
	raw := os.Getenv("CORS_ALLOWED_ORIGINS")
	if strings.TrimSpace(raw) == "" {
		raw = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173"
	}
	allowed := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			allowed = append(allowed, trimmed)
		}
	}
	return allowed
}

// IsOriginAllowed checks whether origin matches the configured allowlist.
func IsOriginAllowed(origin string, allowed []string) bool {
	if origin == "" {
		return false
	}
	return slices.Contains(allowed, "*") || slices.Contains(allowed, origin)
}

// CORS configures Cross-Origin Resource Sharing for the SvelteKit frontend and local dev servers.
func CORS() gin.HandlerFunc {
	allowed := ParseAllowedOrigins()
	hasWildcard := slices.Contains(allowed, "*")

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if slices.Contains(allowed, origin) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
			} else if hasWildcard {
				// Never reflect arbitrary origins with Allow-Credentials when wildcard is used.
				c.Header("Access-Control-Allow-Origin", "*")
			}
			if slices.Contains(allowed, origin) || hasWildcard {
				c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-Token, Idempotency-Key, X-Request-ID")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
				c.Header("Access-Control-Expose-Headers", "X-Request-ID, X-Idempotency-Replayed")
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
