package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/qflow/backend/internal/config"
	"github.com/qflow/backend/internal/handler"
	qmqtt "github.com/qflow/backend/internal/mqtt"
	"github.com/qflow/backend/internal/repository/postgres"
	redisrepo "github.com/qflow/backend/internal/repository/redis"
	"github.com/qflow/backend/internal/service"
	"github.com/qflow/backend/internal/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger := initLogger(cfg.AppEnv)
	isDev := cfg.AppEnv != "production"

	db, err := postgres.NewDB(cfg.DatabaseURL, isDev)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	rdb, err := redisrepo.NewClient(ctx, cfg.RedisAddr, cfg.RedisPassword)
	cancel()
	if err != nil {
		logger.Error("failed to connect to Redis", "error", err)
		os.Exit(1)
	}

	// Repositories
	branchRepo := postgres.NewBranchRepo(db)
	serviceRepo := postgres.NewServiceRepo(db)
	counterRepo := postgres.NewCounterRepo(db)
	userRepo := postgres.NewUserRepo(db)
	deviceRepo := postgres.NewDeviceRepo(db)
	queueRepo := postgres.NewQueueRepo(db)
	analyticsRepo := postgres.NewAnalyticsRepo(db)
	tokenStore := redisrepo.NewTokenStore(rdb)
	etaCache := redisrepo.NewETACache(rdb)
	idempotencyStore := redisrepo.NewIdempotencyStore(rdb)
	wsTicketStore := redisrepo.NewWSTicketStore(rdb)
	iotDedupStore := redisrepo.NewIoTDedupStore(rdb)
	rateLimiter := redisrepo.NewRateLimiter(rdb)

	// WebSocket Hub + Redis Pub/Sub Bridge
	wsHub := ws.NewHub()
	redisBridge := ws.NewRedisBridge(rdb, wsHub, logger)
	bridgeCtx, bridgeCancel := context.WithCancel(context.Background())
	closePubSub, err := redisBridge.Start(bridgeCtx)
	if err != nil {
		logger.Error("failed to start WS Redis Pub/Sub bridge", "error", err)
		os.Exit(1)
	}

	// Services
	authSvc := service.NewAuthService(userRepo, tokenStore, cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	deviceAuthSvc := service.NewDeviceAuthService(deviceRepo)
	branchSvc := service.NewBranchService(branchRepo)
	serviceCatalogSvc := service.NewServiceCatalogService(branchRepo, serviceRepo)
	counterSvc := service.NewCounterService(branchRepo, counterRepo, serviceRepo, userRepo)
	counterSvc.SetEventPublisher(redisBridge)
	userSvc := service.NewUserService(userRepo, branchRepo)
	deviceSvc := service.NewDeviceService(branchRepo, counterRepo, deviceRepo)
	deviceSvc.SetAuthCacheInvalidator(deviceAuthSvc.Invalidate)
	etaCalc := service.NewETACalculator(queueRepo, etaCache)
	snapshotSvc := service.NewSnapshotService(queueRepo, etaCalc)
	queueSvc := service.NewQueueService(queueRepo, etaCalc)
	analyticsSvc := service.NewAnalyticsService(branchRepo, analyticsRepo)

	// MQTT Bridge
	var mqttBridge *qmqtt.Bridge
	if cfg.MQTTBrokerURL != "" {
		mqttBridge, err = qmqtt.NewBridge(qmqtt.BridgeConfig{
			BrokerURL: cfg.MQTTBrokerURL,
			Username:  cfg.MQTTUsername,
			Password:  cfg.MQTTPassword,
		}, queueSvc, queueRepo, deviceRepo, iotDedupStore, redisBridge, logger)
		if err != nil {
			logger.Warn("MQTT broker unavailable at startup, continuing without IoT bridge", "error", err)
		}
	}
	var mqttConnected func() bool
	if mqttBridge != nil {
		queueSvc.SetPublishers(redisBridge, mqttBridge)
		mqttConnected = mqttBridge.IsConnected
	} else {
		queueSvc.SetPublishers(redisBridge, nil)
	}

	// HTTP & WS Router
	router := handler.NewRouter(handler.RouterDeps{
		Logger:            logger,
		IsDev:             isDev,
		AuthSvc:           authSvc,
		DeviceAuthSvc:     deviceAuthSvc,
		IdempotencyStore:  idempotencyStore,
		RateLimiterStore:  rateLimiter,
		RateLimitKioskMin: cfg.RateLimitKioskMin,
		RateLimitTrackMin: cfg.RateLimitTrackMin,
		TrustedProxies:    cfg.TrustedProxies,
		Health:            handler.NewHealthHandler(db, rdb, cfg.MQTTBrokerURL, mqttConnected),
		Auth:              handler.NewAuthHandler(authSvc, int(cfg.JWTRefreshTTL.Seconds()), cfg.CookieSecure),
		Branches:          handler.NewBranchHandler(branchSvc),
		Services:          handler.NewServiceHandler(serviceCatalogSvc),
		Counters:          handler.NewCounterHandler(counterSvc),
		Users:             handler.NewUserHandler(userSvc),
		Queue:             handler.NewQueueHandler(queueSvc),
		WS:                handler.NewWSHandler(wsHub, wsTicketStore, authSvc, deviceAuthSvc, snapshotSvc, queueSvc),
		Devices:           handler.NewDeviceHandler(deviceSvc),
		Analytics:         handler.NewAnalyticsHandler(analyticsSvc),
		Docs:              handler.NewDocsHandler(cfg.OpenAPISpecPath),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		logger.Info("QFlow API server listening", "addr", srv.Addr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	exitCode := 0
	select {
	case sig := <-quit:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-serverErrCh:
		logger.Error("HTTP server crashed", "error", err)
		exitCode = 1
	}

	// 1. Drain HTTP server (max 10s)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", "error", err)
	}

	// 2. Close WebSocket connections and stop Redis Pub/Sub bridge
	wsHub.Shutdown()
	bridgeCancel()
	if err := closePubSub(); err != nil {
		logger.Warn("WS Redis Pub/Sub close error", "error", err)
	}

	// 3. Disconnect MQTT client cleanly
	if mqttBridge != nil {
		mqttBridge.Close()
	}

	// 4. Close Redis & PostgreSQL pools
	if err := rdb.Close(); err != nil {
		logger.Warn("Redis close error", "error", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			logger.Warn("PostgreSQL close error", "error", err)
		}
	}

	logger.Info("QFlow API server stopped cleanly")
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func initLogger(env string) *slog.Logger {
	if env == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
