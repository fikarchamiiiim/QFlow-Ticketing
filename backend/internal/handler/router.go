package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/metrics"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// RouterDeps groups dependencies required to assemble the HTTP and WebSocket router.
type RouterDeps struct {
	Logger            *slog.Logger
	IsDev             bool
	AuthSvc           *service.AuthService
	DeviceAuthSvc     *service.DeviceAuthService
	IdempotencyStore  domain.IdempotencyStore
	RateLimiterStore  domain.RateLimiterStore
	RateLimitKioskMin int
	RateLimitTrackMin int
	TrustedProxies    []string
	Health            *HealthHandler
	Auth              *AuthHandler
	Branches          *BranchHandler
	Services          *ServiceHandler
	Counters          *CounterHandler
	Users             *UserHandler
	Queue             *QueueHandler
	WS                *WSHandler
	Devices           *DeviceHandler
	Analytics         *AnalyticsHandler
	Docs              *DocsHandler
}

// NewRouter constructs the Gin engine with routes across Sprints 1–6, RBAC, CORS, metrics, rate limiting, and docs.
func NewRouter(d RouterDeps) *gin.Engine {
	if !d.IsDev {
		gin.SetMode(gin.ReleaseMode)
	}

	kioskLimit := d.RateLimitKioskMin
	if kioskLimit <= 0 {
		kioskLimit = 30
	}
	trackLimit := d.RateLimitTrackMin
	if trackLimit <= 0 {
		trackLimit = 60
	}

	r := gin.New()
	if err := r.SetTrustedProxies(d.TrustedProxies); err != nil && d.Logger != nil {
		d.Logger.Warn("failed to configure trusted proxies", "error", err)
	}
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		}
		c.Next()
	})
	r.Use(middleware.CORS())
	r.Use(middleware.RequestID())
	r.Use(metrics.HTTPMiddleware())
	r.Use(middleware.StructuredLogger(d.Logger))

	// Liveness, Readiness, Prometheus Metrics & OpenAPI Docs
	r.GET("/healthz", d.Health.Healthz)
	r.GET("/readyz", d.Health.Readyz)
	r.GET("/metrics", metrics.Handler())
	if d.Docs != nil {
		r.GET("/docs", d.Docs.UI)
		r.GET("/docs/openapi.yaml", d.Docs.Spec)
	}

	// WebSocket Upgrade Endpoint (single-use ticket auth via ?ticket=...)
	if d.WS != nil {
		r.GET("/ws", d.WS.Upgrade)
	}

	v1 := r.Group("/api/v1")

	// Auth endpoints
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/login", d.Auth.Login)
		authGroup.POST("/refresh", d.Auth.Refresh)
		authGroup.POST("/logout", d.Auth.Logout)
		authGroup.GET("/me", middleware.AuthMiddleware(d.AuthSvc), d.Auth.Me)
	}

	// WebSocket handshake ticket & TV Display snapshot
	if d.WS != nil {
		v1.POST("/ws/ticket",
			middleware.RateLimitMiddleware(d.RateLimiterStore, "ws_ticket", trackLimit, time.Minute),
			d.WS.IssueWSTicket,
		)
		v1.GET("/display/:branchCode/snapshot",
			middleware.AuthOrDeviceMiddleware(d.AuthSvc, d.DeviceAuthSvc),
			middleware.RequireRoles(
				domain.RoleSuperAdmin,
				domain.RoleBranchAdmin,
				domain.RoleCounterStaff,
				domain.RoleDisplayDevice,
			),
			d.WS.GetDisplaySnapshot,
		)
	}

	// Branches
	branches := v1.Group("/branches", middleware.AuthMiddleware(d.AuthSvc))
	{
		branches.GET("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff),
			d.Branches.List,
		)
		branches.POST("",
			middleware.RequireRoles(domain.RoleSuperAdmin),
			d.Branches.Create,
		)
		branches.GET("/:branchId",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff),
			middleware.BranchScopeMiddleware("branchId"),
			d.Branches.GetByID,
		)
		branches.PATCH("/:branchId",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			middleware.BranchScopeMiddleware("branchId"),
			d.Branches.Update,
		)
	}

	// Branch services (Admin, Kiosk, Display)
	branchServices := v1.Group("/branches/:branchId/services",
		middleware.AuthOrDeviceMiddleware(d.AuthSvc, d.DeviceAuthSvc),
		middleware.BranchScopeMiddleware("branchId"),
	)
	{
		branchServices.GET("",
			middleware.RequireRoles(
				domain.RoleSuperAdmin,
				domain.RoleBranchAdmin,
				domain.RoleCounterStaff,
				domain.RoleKioskDevice,
				domain.RoleDisplayDevice,
			),
			d.Services.ListByBranch,
		)
		branchServices.POST("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Services.Create,
		)
	}

	// Individual service mutations
	servicesGroup := v1.Group("/services", middleware.AuthMiddleware(d.AuthSvc))
	{
		servicesGroup.PATCH("/:serviceId",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Services.Update,
		)
		servicesGroup.DELETE("/:serviceId",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Services.Delete,
		)
	}

	// Branch counters
	branchCounters := v1.Group("/branches/:branchId/counters",
		middleware.AuthMiddleware(d.AuthSvc),
		middleware.BranchScopeMiddleware("branchId"),
	)
	{
		branchCounters.GET("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff),
			d.Counters.ListByBranch,
		)
		branchCounters.POST("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Counters.Create,
		)
	}

	// Individual counter updates & Call Next
	countersGroup := v1.Group("/counters", middleware.AuthMiddleware(d.AuthSvc))
	{
		countersGroup.PATCH("/:counterId",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff),
			d.Counters.Update,
		)
		if d.Queue != nil {
			countersGroup.POST("/:counterId/call-next",
				middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff),
				middleware.IdempotencyMiddleware(d.IdempotencyStore),
				d.Queue.CallNext,
			)
		}
	}

	// Users
	usersGroup := v1.Group("/users", middleware.AuthMiddleware(d.AuthSvc))
	{
		usersGroup.GET("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Users.List,
		)
		usersGroup.POST("",
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			d.Users.Create,
		)
	}

	// IoT Devices
	if d.Devices != nil {
		branchDevices := v1.Group("/branches/:branchId/devices",
			middleware.AuthMiddleware(d.AuthSvc),
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			middleware.BranchScopeMiddleware("branchId"),
		)
		{
			branchDevices.GET("", d.Devices.ListByBranch)
			branchDevices.POST("", d.Devices.Register)
		}

		devicesGroup := v1.Group("/devices", middleware.AuthMiddleware(d.AuthSvc))
		{
			devicesGroup.POST("/:deviceId/rotate-secret",
				middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
				d.Devices.RotateSecret,
			)
		}
	}

	// Branch Analytics & CSV Export (Sprint 6)
	if d.Analytics != nil {
		branchAnalytics := v1.Group("/branches/:branchId/analytics",
			middleware.AuthMiddleware(d.AuthSvc),
			middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
			middleware.BranchScopeMiddleware("branchId"),
		)
		{
			branchAnalytics.GET("/summary", d.Analytics.Summary)
			branchAnalytics.GET("/export", d.Analytics.ExportCSV)
		}
	}

	// Kiosk, Public Tracker, and Ticket Lifecycle
	if d.Queue != nil {
		kiosk := v1.Group("/kiosk")
		{
			kiosk.GET("/:branchCode/menu", d.Queue.GetKioskMenu)
			kiosk.POST("/:branchCode/tickets",
				middleware.AuthOrDeviceMiddleware(d.AuthSvc, d.DeviceAuthSvc),
				middleware.RequireRoles(domain.RoleKioskDevice, domain.RoleCounterStaff, domain.RoleBranchAdmin, domain.RoleSuperAdmin),
				middleware.RateLimitMiddleware(d.RateLimiterStore, "kiosk", kioskLimit, time.Minute),
				middleware.IdempotencyMiddleware(d.IdempotencyStore),
				d.Queue.IssueTicket,
			)
		}

		v1.GET("/public/track/:trackingToken",
			middleware.RateLimitMiddleware(d.RateLimiterStore, "track", trackLimit, time.Minute),
			d.Queue.TrackJourney,
		)

		ticketsGroup := v1.Group("/tickets", middleware.AuthMiddleware(d.AuthSvc))
		{
			staffRoles := middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff)
			ticketsGroup.POST("/:ticketId/recall", staffRoles, d.Queue.Recall)
			ticketsGroup.POST("/:ticketId/serve", staffRoles, d.Queue.Serve)
			ticketsGroup.POST("/:ticketId/hold", staffRoles, d.Queue.Hold)
			ticketsGroup.POST("/:ticketId/resume", staffRoles, d.Queue.Resume)
			ticketsGroup.POST("/:ticketId/skip", staffRoles, d.Queue.Skip)
			ticketsGroup.POST("/:ticketId/requeue", staffRoles, d.Queue.Requeue)
			ticketsGroup.POST("/:ticketId/complete", staffRoles, d.Queue.Complete)
			ticketsGroup.POST("/:ticketId/transfer",
				staffRoles,
				middleware.IdempotencyMiddleware(d.IdempotencyStore),
				d.Queue.Transfer,
			)
			ticketsGroup.POST("/:ticketId/cancel",
				middleware.RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
				d.Queue.Cancel,
			)
		}
	}

	return r
}
