package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "qflow_http_requests_total",
			Help: "Total number of HTTP requests processed by QFlow API.",
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "qflow_http_request_duration_seconds",
			Help:    "HTTP request latency distribution in seconds.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		},
		[]string{"method", "path"},
	)

	WSActiveConnections = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "qflow_ws_active_connections",
			Help: "Current number of active WebSocket connections per branch.",
		},
		[]string{"branch_id"},
	)

	TicketsIssuedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "qflow_tickets_issued_total",
			Help: "Total number of queue tickets issued.",
		},
		[]string{"branch_id", "service_code", "priority"},
	)

	TicketWaitSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "qflow_ticket_wait_seconds",
			Help:    "Waiting time from ticket creation to serving start in seconds.",
			Buckets: []float64{10, 30, 60, 120, 300, 600, 900, 1800, 3600},
		},
		[]string{"branch_id", "service_code"},
	)

	MQTTMessagesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "qflow_mqtt_messages_total",
			Help: "Total number of MQTT messages handled or published by QFlow.",
		},
		[]string{"direction", "topic_kind"},
	)

	IoTDevicesOnline = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "qflow_iot_devices_online",
			Help: "Current number of online IoT devices tracked per branch.",
		},
		[]string{"branch_id"},
	)
)

// HTTPMiddleware records request counts and latency using route templates to avoid label explosion.
func HTTPMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		if path == "/metrics" {
			return
		}

		status := strconv.Itoa(c.Writer.Status())
		HTTPRequestsTotal.WithLabelValues(c.Request.Method, path, status).Inc()
		HTTPRequestDurationSeconds.WithLabelValues(c.Request.Method, path).Observe(time.Since(start).Seconds())
	}
}

// Handler returns the Prometheus HTTP scrape handler for GET /metrics.
func Handler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// IncWSConnection increments active WebSocket connections for a branch.
func IncWSConnection(branchID string) {
	if branchID == "" {
		branchID = "unknown"
	}
	WSActiveConnections.WithLabelValues(branchID).Inc()
}

// DecWSConnection decrements active WebSocket connections for a branch.
func DecWSConnection(branchID string) {
	if branchID == "" {
		branchID = "unknown"
	}
	WSActiveConnections.WithLabelValues(branchID).Dec()
}

// RecordTicketIssued increments ticket issuance counter.
func RecordTicketIssued(branchID, serviceCode, priority string) {
	TicketsIssuedTotal.WithLabelValues(branchID, serviceCode, priority).Inc()
}

// ObserveTicketWait records wait duration in seconds when a ticket begins serving.
func ObserveTicketWait(branchID, serviceCode string, waitSeconds float64) {
	if waitSeconds < 0 {
		waitSeconds = 0
	}
	TicketWaitSeconds.WithLabelValues(branchID, serviceCode).Observe(waitSeconds)
}

// RecordMQTTMessage increments MQTT message counter.
func RecordMQTTMessage(direction, topicKind string) {
	MQTTMessagesTotal.WithLabelValues(direction, topicKind).Inc()
}

// SetIoTDevicesOnline sets the current online device gauge for a branch.
func SetIoTDevicesOnline(branchID string, count int) {
	IoTDevicesOnline.WithLabelValues(branchID).Set(float64(count))
}
