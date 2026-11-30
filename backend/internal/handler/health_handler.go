package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// HealthHandler exposes /healthz and /readyz probes.
type HealthHandler struct {
	db            *gorm.DB
	rdb           *goredis.Client
	mqttBrokerURL string
	mqttConnected func() bool
}

func NewHealthHandler(db *gorm.DB, rdb *goredis.Client, mqttBrokerURL string, mqttConnected func() bool) *HealthHandler {
	return &HealthHandler{
		db:            db,
		rdb:           rdb,
		mqttBrokerURL: mqttBrokerURL,
		mqttConnected: mqttConnected,
	}
}

func (h *HealthHandler) Healthz(c *gin.Context) {
	Success(c, http.StatusOK, gin.H{"status": "ok"})
}

func (h *HealthHandler) Readyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	checks := gin.H{}
	healthy := true

	sqlDB, err := h.db.DB()
	if err != nil {
		checks["postgres"] = "error"
		healthy = false
	} else if err := sqlDB.PingContext(ctx); err != nil {
		checks["postgres"] = "down"
		healthy = false
	} else {
		checks["postgres"] = "ok"
	}

	if err := h.rdb.Ping(ctx).Err(); err != nil {
		checks["redis"] = "down"
		healthy = false
	} else {
		checks["redis"] = "ok"
	}

	if h.mqttBrokerURL != "" {
		if h.mqttConnected != nil && h.mqttConnected() {
			checks["mqtt"] = "ok"
		} else {
			checks["mqtt"] = "down"
			healthy = false
		}
	}

	if !healthy {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": gin.H{
				"code":    "SERVICE_UNAVAILABLE",
				"message": "one or more dependencies are not ready",
				"details": checks,
			},
		})
		return
	}

	Success(c, http.StatusOK, gin.H{
		"status": "ready",
		"checks": checks,
	})
}
