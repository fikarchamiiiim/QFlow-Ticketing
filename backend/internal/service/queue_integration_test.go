package service_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/repository/postgres"
	redisrepo "github.com/qflow/backend/internal/repository/redis"
	"github.com/qflow/backend/internal/service"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/gorm"
)

type testInfra struct {
	db        *gorm.DB
	queueRepo *postgres.QueueRepo
	branch    *domain.Branch
	svcA      *domain.Service
	svcB      *domain.Service
	queueSvc  *service.QueueService
	cleanup   func()
}

func setupQueueTestInfra(t *testing.T) *testInfra {
	t.Helper()
	ctx := context.Background()

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("qflow_test"),
		tcpostgres.WithUsername("qflow"),
		tcpostgres.WithPassword("qflow_secret"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		t.Fatalf("start redis container: %v", err)
	}

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		_ = redisContainer.Terminate(ctx)
		t.Fatalf("postgres dsn: %v", err)
	}

	redisEndpoint, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		_ = redisContainer.Terminate(ctx)
		t.Fatalf("redis endpoint: %v", err)
	}

	db, err := postgres.NewDB(dsn, false)
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		_ = redisContainer.Terminate(ctx)
		t.Fatalf("connect gorm: %v", err)
	}

	// Apply explicit SQL migration
	migrationPath := filepath.Join("..", "..", "migrations", "000001_init_schema.up.sql")
	sqlBytes, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	rdb, err := redisrepo.NewClient(ctx, redisEndpoint, "")
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}

	branchRepo := postgres.NewBranchRepo(db)
	serviceRepo := postgres.NewServiceRepo(db)
	queueRepo := postgres.NewQueueRepo(db)
	etaCache := redisrepo.NewETACache(rdb)
	etaCalc := service.NewETACalculator(queueRepo, etaCache)
	queueSvc := service.NewQueueService(queueRepo, etaCalc)

	now := time.Now().UTC()
	branch := &domain.Branch{
		ID:                    uuid.New(),
		Code:                  "RS-TEST",
		Name:                  "RS Test",
		Timezone:              "Asia/Jakarta",
		MaxRecall:             3,
		RecallCooldownSeconds: 0, // overridden in specific cooldown test
		RequeueGraceMinutes:   60,
		IsActive:              true,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := branchRepo.Create(ctx, branch); err != nil {
		t.Fatalf("create branch: %v", err)
	}

	svcA := &domain.Service{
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
	svcB := &domain.Service{
		ID:                 uuid.New(),
		BranchID:           branch.ID,
		Code:               "FARMASI",
		Name:               "Farmasi",
		Prefix:             "F",
		AvgServiceSeconds:  240,
		PriorityRatioLimit: 2,
		OpenTime:           "00:00:00",
		CloseTime:          "23:59:59",
		IsActive:           true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := serviceRepo.Create(ctx, svcA); err != nil {
		t.Fatalf("create svcA: %v", err)
	}
	if err := serviceRepo.Create(ctx, svcB); err != nil {
		t.Fatalf("create svcB: %v", err)
	}

	cleanup := func() {
		_ = rdb.Close()
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = redisContainer.Terminate(ctx)
		_ = pgContainer.Terminate(ctx)
	}

	return &testInfra{
		db:        db,
		queueRepo: queueRepo,
		branch:    branch,
		svcA:      svcA,
		svcB:      svcB,
		queueSvc:  queueSvc,
		cleanup:   cleanup,
	}
}

func TestQueueIntegration_ConcurrencyAndJourney(t *testing.T) {
	infra := setupQueueTestInfra(t)
	defer infra.cleanup()

	ctx := context.Background()
	counterRepo := postgres.NewCounterRepo(infra.db)
	branchRepo := postgres.NewBranchRepo(infra.db)

	staffID := uuid.New()
	userRepo := postgres.NewUserRepo(infra.db)
	if err := userRepo.Create(ctx, &domain.User{
		ID:           staffID,
		BranchID:     &infra.branch.ID,
		Username:     "staff_test",
		FullName:     "Staff Test",
		PasswordHash: "x",
		Role:         domain.RoleCounterStaff,
		IsActive:     true,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create staff user: %v", err)
	}

	adminActor := &domain.Actor{
		UserID:   &staffID,
		BranchID: &infra.branch.ID,
		Role:     domain.RoleBranchAdmin,
		Username: "admin_test",
	}
	kioskActor := &domain.Actor{
		DeviceID: &staffID,
		BranchID: &infra.branch.ID,
		Role:     domain.RoleKioskDevice,
		Username: "kiosk-test-01",
		IsDevice: true,
	}

	// 1. Concurrency IssueTicket: 25 parallel goroutines -> A-001..A-025 with 0 duplicates
	t.Run("25 parallel IssueTicket zero duplicates", func(t *testing.T) {
		const n = 25
		var wg sync.WaitGroup
		results := make(chan string, n)
		errs := make(chan error, n)

		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := infra.queueSvc.IssueTicket(ctx, kioskActor, infra.branch.Code, service.IssueTicketInput{
					ServiceID: infra.svcA.ID,
					Priority:  domain.PriorityRegular,
				})
				if err != nil {
					errs <- err
					return
				}
				results <- res.Ticket.TicketNumber
			}()
		}
		wg.Wait()
		close(results)
		close(errs)

		for err := range errs {
			t.Fatalf("IssueTicket error: %v", err)
		}

		nums := make([]string, 0, n)
		seen := make(map[string]struct{}, n)
		for num := range results {
			if _, dup := seen[num]; dup {
				t.Fatalf("duplicate ticket number issued: %s", num)
			}
			seen[num] = struct{}{}
			nums = append(nums, num)
		}
		sort.Strings(nums)
		if len(nums) != n || nums[0] != "A-001" || nums[n-1] != "A-025" {
			t.Fatalf("unexpected issued numbers: count=%d first=%s last=%s", len(nums), nums[0], nums[len(nums)-1])
		}

		var eventCount int64
		if err := infra.db.Raw("SELECT COUNT(*) FROM ticket_events WHERE branch_id = ? AND event_type = 'TICKET_CREATED'", infra.branch.ID).Scan(&eventCount).Error; err != nil {
			t.Fatalf("count events: %v", err)
		}
		if eventCount != n {
			t.Fatalf("expected %d TICKET_CREATED events, got %d", n, eventCount)
		}
	})

	// 2. Concurrency CallNextTicket: 10 parallel OPEN counters -> 10 distinct tickets, 0 double-call
	t.Run("10 parallel CallNextTicket zero double-call", func(t *testing.T) {
		counters := make([]*domain.Counter, 0, 10)
		for i := 1; i <= 10; i++ {
			c := &domain.Counter{
				ID:        uuid.New(),
				BranchID:  infra.branch.ID,
				Code:      fmt.Sprintf("C%02d", i),
				Name:      fmt.Sprintf("Loket %d", i),
				Status:    domain.CounterStatusOpen,
				CreatedAt: time.Now().UTC(),
				UpdatedAt: time.Now().UTC(),
			}
			if err := counterRepo.Create(ctx, c, []uuid.UUID{infra.svcA.ID}); err != nil {
				t.Fatalf("create counter %d: %v", i, err)
			}
			counters = append(counters, c)
		}

		var wg sync.WaitGroup
		calledIDs := make(chan uuid.UUID, 10)
		errs := make(chan error, 10)

		for _, c := range counters {
			c := c
			wg.Add(1)
			go func() {
				defer wg.Done()
				tkt, err := infra.queueSvc.CallNextTicket(ctx, adminActor, c.ID)
				if err != nil {
					errs <- err
					return
				}
				calledIDs <- tkt.ID
			}()
		}
		wg.Wait()
		close(calledIDs)
		close(errs)

		for err := range errs {
			t.Fatalf("CallNextTicket error: %v", err)
		}

		seen := make(map[uuid.UUID]struct{}, 10)
		for id := range calledIDs {
			if _, dup := seen[id]; dup {
				t.Fatalf("double-call detected for ticket %s", id)
			}
			seen[id] = struct{}{}
		}
		if len(seen) != 10 {
			t.Fatalf("expected 10 distinct tickets called, got %d", len(seen))
		}
	})

	// 3. Priority Anti-Starvation 2:1 + EMERGENCY + Fallback on svcB
	t.Run("Priority 2:1 anti-starvation + EMERGENCY on svcB", func(t *testing.T) {
		counterB := &domain.Counter{
			ID:        uuid.New(),
			BranchID:  infra.branch.ID,
			Code:      "CB1",
			Name:      "Loket Farmasi",
			Status:    domain.CounterStatusOpen,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		if err := counterRepo.Create(ctx, counterB, []uuid.UUID{infra.svcB.ID}); err != nil {
			t.Fatalf("create counterB: %v", err)
		}

		// Issue: R1, R2, P1, P2, P3, E1
		priorities := []domain.TicketPriority{
			domain.PriorityRegular,
			domain.PriorityRegular,
			domain.PriorityPriority,
			domain.PriorityPriority,
			domain.PriorityPriority,
			domain.PriorityEmergency,
		}
		for _, p := range priorities {
			if _, err := infra.queueSvc.IssueTicket(ctx, kioskActor, infra.branch.Code, service.IssueTicketInput{
				ServiceID: infra.svcB.ID,
				Priority:  p,
			}); err != nil {
				t.Fatalf("issue %s: %v", p, err)
			}
		}

		// Expected call order: EMERGENCY, PRIORITY, PRIORITY, REGULAR, PRIORITY, REGULAR
		wantOrder := []domain.TicketPriority{
			domain.PriorityEmergency,
			domain.PriorityPriority,
			domain.PriorityPriority,
			domain.PriorityRegular,
			domain.PriorityPriority,
			domain.PriorityRegular,
		}
		for i, wantPrio := range wantOrder {
			tkt, err := infra.queueSvc.CallNextTicket(ctx, adminActor, counterB.ID)
			if err != nil {
				t.Fatalf("call #%d failed: %v", i, err)
			}
			if tkt.Priority != wantPrio {
				t.Fatalf("call #%d: got priority %s, want %s (ticket=%s)", i, tkt.Priority, wantPrio, tkt.TicketNumber)
			}
			if _, err := infra.queueSvc.StartServing(ctx, adminActor, tkt.ID); err != nil {
				t.Fatalf("serve #%d failed: %v", i, err)
			}
			if _, err := infra.queueSvc.CompleteTicket(ctx, adminActor, tkt.ID); err != nil {
				t.Fatalf("complete #%d failed: %v", i, err)
			}
		}
	})

	// 4. Full Lifecycle: Recall cooldown/max, Hold/Resume, Transfer, Skip/Requeue, Complete & TrackJourney
	t.Run("Full lifecycle + Multi-stage transfer + TrackJourney", func(t *testing.T) {
		// Enable 30s recall cooldown temporarily to test RECALL_COOLDOWN
		infra.branch.RecallCooldownSeconds = 30
		infra.branch.MaxRecall = 2
		if err := branchRepo.Update(ctx, infra.branch); err != nil {
			t.Fatalf("update branch recall settings: %v", err)
		}

		counterLife := &domain.Counter{
			ID:        uuid.New(),
			BranchID:  infra.branch.ID,
			Code:      "CLIFE",
			Name:      "Loket Lifecycle",
			Status:    domain.CounterStatusOpen,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		if err := counterRepo.Create(ctx, counterLife, []uuid.UUID{infra.svcB.ID}); err != nil {
			t.Fatalf("create counterLife: %v", err)
		}

		issued, err := infra.queueSvc.IssueTicket(ctx, kioskActor, infra.branch.Code, service.IssueTicketInput{
			ServiceID: infra.svcB.ID,
			Priority:  domain.PriorityRegular,
		})
		if err != nil {
			t.Fatalf("issue lifecycle ticket: %v", err)
		}

		called, err := infra.queueSvc.CallNextTicket(ctx, adminActor, counterLife.ID)
		if err != nil {
			t.Fatalf("call next: %v", err)
		}
		if called.ID != issued.Ticket.ID {
			t.Fatalf("expected ticket %s, got %s", issued.Ticket.ID, called.ID)
		}

		// Recall blocked by cooldown
		_, err = infra.queueSvc.RecallTicket(ctx, adminActor, called.ID)
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeRecallCooldown {
			t.Fatalf("expected RECALL_COOLDOWN, got %v", err)
		}

		// Disable cooldown, recall once (recall_count becomes 2 == MaxRecall), second recall hits MAX_RECALL_REACHED
		infra.branch.RecallCooldownSeconds = 0
		if err := branchRepo.Update(ctx, infra.branch); err != nil {
			t.Fatalf("update branch: %v", err)
		}
		recalled, err := infra.queueSvc.RecallTicket(ctx, adminActor, called.ID)
		if err != nil || recalled.RecallCount != 2 {
			t.Fatalf("expected recall_count=2, got %+v err=%v", recalled, err)
		}
		_, err = infra.queueSvc.RecallTicket(ctx, adminActor, called.ID)
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeMaxRecallReached {
			t.Fatalf("expected MAX_RECALL_REACHED, got %v", err)
		}

		// Serve -> Hold -> Resume -> Transfer (svcB -> svcA)
		if _, err := infra.queueSvc.StartServing(ctx, adminActor, called.ID); err != nil {
			t.Fatalf("StartServing: %v", err)
		}
		if _, err := infra.queueSvc.HoldTicket(ctx, adminActor, called.ID, "ambil KTP"); err != nil {
			t.Fatalf("HoldTicket: %v", err)
		}
		if _, err := infra.queueSvc.ResumeTicket(ctx, adminActor, called.ID, &counterLife.ID); err != nil {
			t.Fatalf("ResumeTicket: %v", err)
		}

		xfer, err := infra.queueSvc.TransferTicket(ctx, adminActor, called.ID, infra.svcA.ID, domain.PriorityEmergency)
		if err != nil {
			t.Fatalf("TransferTicket: %v", err)
		}
		if xfer.OldTicket.Status != domain.StatusTransferred || xfer.NewTicket.Status != domain.StatusWaiting {
			t.Fatalf("unexpected transfer statuses: old=%s new=%s", xfer.OldTicket.Status, xfer.NewTicket.Status)
		}
		if xfer.NewTicket.JourneyID != issued.Journey.ID {
			t.Fatalf("transfer must preserve journey_id")
		}

		// TrackJourney returns 2 chronological stages with same tracking token
		track, err := infra.queueSvc.TrackJourney(ctx, issued.Journey.TrackingToken)
		if err != nil {
			t.Fatalf("TrackJourney: %v", err)
		}
		if len(track.Stages) != 2 || track.ActiveStage == nil || track.ActiveStage.Ticket.ID != xfer.NewTicket.ID {
			t.Fatalf("unexpected journey stages: %+v", track)
		}

		// Call new transferred ticket -> Skip -> Requeue
		counterA := &domain.Counter{
			ID:        uuid.New(),
			BranchID:  infra.branch.ID,
			Code:      "CA_SKIP",
			Name:      "Loket A Skip",
			Status:    domain.CounterStatusOpen,
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		if err := counterRepo.Create(ctx, counterA, []uuid.UUID{infra.svcA.ID}); err != nil {
			t.Fatalf("create counterA: %v", err)
		}
		calledXfer, err := infra.queueSvc.CallNextTicket(ctx, adminActor, counterA.ID)
		if err != nil || calledXfer.ID != xfer.NewTicket.ID {
			t.Fatalf("expected emergency transferred ticket %s, got %+v err=%v", xfer.NewTicket.ID, calledXfer, err)
		}
		if _, err := infra.queueSvc.SkipTicket(ctx, adminActor, calledXfer.ID); err != nil {
			t.Fatalf("SkipTicket: %v", err)
		}
		requeued, err := infra.queueSvc.RequeueTicket(ctx, adminActor, calledXfer.ID)
		if err != nil || requeued.Status != domain.StatusWaiting || requeued.CounterID != nil {
			t.Fatalf("RequeueTicket failed: %+v err=%v", requeued, err)
		}
	})
}
