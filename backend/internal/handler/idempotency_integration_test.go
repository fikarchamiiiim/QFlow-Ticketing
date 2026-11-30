package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/handler"
	"github.com/qflow/backend/internal/repository/postgres"
	redisrepo "github.com/qflow/backend/internal/repository/redis"
	"github.com/qflow/backend/internal/service"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/bcrypt"
)

func TestHTTPIdempotency_IssueTicket(t *testing.T) {
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("qflow_http_test"),
		tcpostgres.WithUsername("qflow"),
		tcpostgres.WithPassword("qflow_secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	defer func() { _ = pgContainer.Terminate(ctx) }()

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis: %v", err)
	}
	defer func() { _ = redisContainer.Terminate(ctx) }()

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	redisAddr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}

	db, err := postgres.NewDB(dsn, false)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	sqlBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", "000001_init_schema.up.sql"))
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		t.Fatalf("exec migration: %v", err)
	}

	rdb, err := redisrepo.NewClient(ctx, redisAddr, "")
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	branchRepo := postgres.NewBranchRepo(db)
	serviceRepo := postgres.NewServiceRepo(db)
	deviceRepo := postgres.NewDeviceRepo(db)
	userRepo := postgres.NewUserRepo(db)
	queueRepo := postgres.NewQueueRepo(db)
	tokenStore := redisrepo.NewTokenStore(rdb)
	etaCache := redisrepo.NewETACache(rdb)
	idemStore := redisrepo.NewIdempotencyStore(rdb)

	now := time.Now().UTC()
	branch := &domain.Branch{
		ID:                    uuid.New(),
		Code:                  "RS-IDEM",
		Name:                  "RS Idempotency",
		Timezone:              "Asia/Jakarta",
		MaxRecall:             3,
		RecallCooldownSeconds: 10,
		RequeueGraceMinutes:   60,
		IsActive:              true,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := branchRepo.Create(ctx, branch); err != nil {
		t.Fatalf("create branch: %v", err)
	}

	svc := &domain.Service{
		ID:                 uuid.New(),
		BranchID:           branch.ID,
		Code:               "PENDAFTARAN",
		Name:               "Pendaftaran",
		Prefix:             "A",
		AvgServiceSeconds:  180,
		PriorityRatioLimit: 2,
		OpenTime:           "00:00:00",
		CloseTime:          "23:59:59",
		IsActive:           true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := serviceRepo.Create(ctx, svc); err != nil {
		t.Fatalf("create service: %v", err)
	}

	secretHash, _ := bcrypt.GenerateFromPassword([]byte("dev-secret"), bcrypt.MinCost)
	if err := deviceRepo.UpsertByUID(ctx, &domain.IoTDevice{
		ID:             uuid.New(),
		BranchID:       branch.ID,
		DeviceUID:      "kiosk-idem-01",
		DeviceType:     domain.DeviceKioskWeb,
		AuthSecretHash: string(secretHash),
		Status:         domain.DeviceOffline,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("create device: %v", err)
	}

	authSvc := service.NewAuthService(userRepo, tokenStore, "test-jwt-secret-key-32-bytes-min", 15*time.Minute, 24*time.Hour)
	deviceAuthSvc := service.NewDeviceAuthService(deviceRepo)
	etaCalc := service.NewETACalculator(queueRepo, etaCache)
	queueSvc := service.NewQueueService(queueRepo, etaCalc)

	router := handler.NewRouter(handler.RouterDeps{
		Logger:           slog.New(slog.NewTextHandler(os.Stdout, nil)),
		IsDev:            true,
		AuthSvc:          authSvc,
		DeviceAuthSvc:    deviceAuthSvc,
		IdempotencyStore: idemStore,
		Health:           handler.NewHealthHandler(db, rdb, "", nil),
		Auth:             handler.NewAuthHandler(authSvc, 3600, false),
		Queue:            handler.NewQueueHandler(queueSvc),
	})

	payload, _ := json.Marshal(map[string]string{
		"service_id": svc.ID.String(),
		"priority":   "REGULAR",
	})

	// First request
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/kiosk/RS-IDEM/tickets", bytes.NewReader(payload))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Device-Token", "kiosk-idem-01:dev-secret")
	req1.Header.Set("Idempotency-Key", "idem-key-001")
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusCreated {
		t.Fatalf("first request expected 201, got %d (%s)", w1.Code, w1.Body.String())
	}

	// Duplicate request with same Idempotency-Key
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/kiosk/RS-IDEM/tickets", bytes.NewReader(payload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Device-Token", "kiosk-idem-01:dev-secret")
	req2.Header.Set("Idempotency-Key", "idem-key-001")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusCreated {
		t.Fatalf("replayed request expected 201, got %d (%s)", w2.Code, w2.Body.String())
	}
	if w2.Header().Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("expected X-Idempotency-Replayed=true header")
	}
	if w1.Body.String() != w2.Body.String() {
		t.Fatalf("expected identical cached JSON body on replay")
	}

	var ticketCount int64
	if err := db.Raw("SELECT COUNT(*) FROM tickets WHERE branch_id = ?", branch.ID).Scan(&ticketCount).Error; err != nil {
		t.Fatalf("count tickets: %v", err)
	}
	if ticketCount != 1 {
		t.Fatalf("expected exactly 1 ticket row in PostgreSQL, got %d", ticketCount)
	}
}
