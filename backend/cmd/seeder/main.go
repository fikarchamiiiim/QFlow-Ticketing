package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/repository/postgres"
	"golang.org/x/crypto/bcrypt"
)

type seedServiceSpec struct {
	Code              string
	Name              string
	Prefix            string
	AvgServiceSeconds int
}

type seedCounterSpec struct {
	Code         string
	Name         string
	ServiceCodes []string
	StaffUser    string
}

func main() {
	_ = godotenv.Load(".env", "../.env")

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "production" && os.Getenv("ALLOW_PROD_SEED") != "true" {
		slog.Error("refusing to run demo seeder in production without ALLOW_PROD_SEED=true")
		os.Exit(1)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		slog.Error("DATABASE_URL environment variable is required")
		os.Exit(1)
	}

	db, err := postgres.NewDB(dbURL, false)
	if err != nil {
		slog.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	ctx := context.Background()
	branchRepo := postgres.NewBranchRepo(db)
	serviceRepo := postgres.NewServiceRepo(db)
	counterRepo := postgres.NewCounterRepo(db)
	userRepo := postgres.NewUserRepo(db)
	deviceRepo := postgres.NewDeviceRepo(db)

	// 1. Ensure superadmin user
	if err := ensureUser(ctx, userRepo, nil, "superadmin", "Super Admin QFlow", "SuperAdmin123!", domain.RoleSuperAdmin); err != nil {
		slog.Error("failed to seed superadmin", "error", err)
		os.Exit(1)
	}

	// 2. Seed 2 demo branches: RS Sehat Pusat & RS Sehat Selatan
	pusat, err := ensureBranch(ctx, branchRepo, "RS-PUSAT", "RS Sehat Pusat", "Jl. Merdeka No. 10, Jakarta Pusat")
	if err != nil {
		slog.Error("failed to seed RS-PUSAT", "error", err)
		os.Exit(1)
	}
	selatan, err := ensureBranch(ctx, branchRepo, "RS-SELATAN", "RS Sehat Selatan", "Jl. TB Simatupang No. 88, Jakarta Selatan")
	if err != nil {
		slog.Error("failed to seed RS-SELATAN", "error", err)
		os.Exit(1)
	}

	// 3. Seed services, users, counters, and web devices per branch
	defaultServices := []seedServiceSpec{
		{Code: "PENDAFTARAN", Name: "Pendaftaran", Prefix: "A", AvgServiceSeconds: 180},
		{Code: "POLI_UMUM", Name: "Poli Umum", Prefix: "B", AvgServiceSeconds: 360},
		{Code: "POLI_GIGI", Name: "Poli Gigi", Prefix: "C", AvgServiceSeconds: 480},
		{Code: "FARMASI", Name: "Farmasi", Prefix: "F", AvgServiceSeconds: 240},
	}

	pusatUsers := map[string]string{
		"admin":   "admin_pusat",
		"staff_1": "staff_pusat_1",
		"staff_2": "staff_pusat_2",
	}
	if err := seedBranchResources(ctx, serviceRepo, counterRepo, userRepo, deviceRepo, pusat, defaultServices, pusatUsers, "pusat"); err != nil {
		slog.Error("failed to seed RS-PUSAT resources", "error", err)
		os.Exit(1)
	}

	selatanUsers := map[string]string{
		"admin":   "admin_selatan",
		"staff_1": "staff_selatan_1",
	}
	if err := seedBranchResources(ctx, serviceRepo, counterRepo, userRepo, deviceRepo, selatan, defaultServices, selatanUsers, "selatan"); err != nil {
		slog.Error("failed to seed RS-SELATAN resources", "error", err)
		os.Exit(1)
	}

	slog.Info("QFlow demo seed completed successfully",
		"branches", []string{pusat.Code + ":" + pusat.ID.String(), selatan.Code + ":" + selatan.ID.String()},
	)
}

func seedBranchResources(
	ctx context.Context,
	serviceRepo *postgres.ServiceRepo,
	counterRepo *postgres.CounterRepo,
	userRepo *postgres.UserRepo,
	deviceRepo *postgres.DeviceRepo,
	branch *domain.Branch,
	serviceSpecs []seedServiceSpec,
	usernames map[string]string,
	slug string,
) error {
	// Services
	existingServices, err := serviceRepo.ListByBranch(ctx, branch.ID)
	if err != nil {
		return err
	}
	svcByCode := make(map[string]domain.Service, len(existingServices))
	for _, s := range existingServices {
		svcByCode[s.Code] = s
	}

	now := time.Now().UTC()
	for _, spec := range serviceSpecs {
		if _, ok := svcByCode[spec.Code]; ok {
			continue
		}
		svc := &domain.Service{
			ID:                 uuid.New(),
			BranchID:           branch.ID,
			Code:               spec.Code,
			Name:               spec.Name,
			Prefix:             spec.Prefix,
			AvgServiceSeconds:  spec.AvgServiceSeconds,
			PriorityRatioLimit: 2,
			OpenTime:           "07:00:00",
			CloseTime:          "21:00:00",
			IsActive:           true,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := serviceRepo.Create(ctx, svc); err != nil {
			return err
		}
		svcByCode[spec.Code] = *svc
	}

	// Users
	if err := ensureUser(ctx, userRepo, &branch.ID, usernames["admin"], "Admin "+branch.Name, "Password123!", domain.RoleBranchAdmin); err != nil {
		return err
	}
	userIDs := map[string]*uuid.UUID{}
	for key, uname := range usernames {
		if key == "admin" {
			continue
		}
		if err := ensureUser(ctx, userRepo, &branch.ID, uname, "Petugas "+uname, "Password123!", domain.RoleCounterStaff); err != nil {
			return err
		}
		u, err := userRepo.FindByUsername(ctx, uname)
		if err != nil {
			return err
		}
		uid := u.ID
		userIDs[key] = &uid
	}

	// Counters (3 per branch)
	counterSpecs := []seedCounterSpec{
		{Code: "C1", Name: "Loket 1 - Pendaftaran", ServiceCodes: []string{"PENDAFTARAN"}, StaffUser: "staff_1"},
		{Code: "C2", Name: "Loket 2 - Poli", ServiceCodes: []string{"POLI_UMUM", "POLI_GIGI"}, StaffUser: "staff_2"},
		{Code: "C3", Name: "Loket 3 - Farmasi", ServiceCodes: []string{"FARMASI"}},
	}

	existingCounters, err := counterRepo.ListByBranch(ctx, branch.ID)
	if err != nil {
		return err
	}
	counterByCode := make(map[string]domain.Counter, len(existingCounters))
	for _, c := range existingCounters {
		counterByCode[c.Code] = c
	}

	for _, spec := range counterSpecs {
		if _, ok := counterByCode[spec.Code]; ok {
			continue
		}
		var svcIDs []uuid.UUID
		for _, code := range spec.ServiceCodes {
			if svc, ok := svcByCode[code]; ok {
				svcIDs = append(svcIDs, svc.ID)
			}
		}
		counter := &domain.Counter{
			ID:             uuid.New(),
			BranchID:       branch.ID,
			Code:           spec.Code,
			Name:           spec.Name,
			Status:         domain.CounterStatusOpen,
			AssignedUserID: userIDs[spec.StaffUser],
			ServiceIDs:     svcIDs,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := counterRepo.Create(ctx, counter, svcIDs); err != nil {
			return err
		}
	}

	// Web Kiosk & Display devices (X-Device-Token: <device_uid>:<secret>)
	deviceSecretHash, err := bcrypt.GenerateFromPassword([]byte("dev-secret-123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	webDevices := []struct {
		UID  string
		Type domain.DeviceType
	}{
		{UID: "kiosk-" + slug + "-01", Type: domain.DeviceKioskWeb},
		{UID: "display-" + slug + "-01", Type: domain.DeviceDisplayWeb},
	}
	for _, wd := range webDevices {
		dev := &domain.IoTDevice{
			ID:             uuid.New(),
			BranchID:       branch.ID,
			DeviceUID:      wd.UID,
			DeviceType:     wd.Type,
			AuthSecretHash: string(deviceSecretHash),
			Status:         domain.DeviceOffline,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := deviceRepo.UpsertByUID(ctx, dev); err != nil {
			return err
		}
	}

	// Seed IoT simulator & hardware devices for RS-PUSAT
	if slug == "pusat" {
		simCounters := []string{"C1", "C2", "C3"}
		updatedCounters, err := counterRepo.ListByBranch(ctx, branch.ID)
		if err != nil {
			return err
		}
		cntIDByCode := make(map[string]uuid.UUID, len(updatedCounters))
		for _, c := range updatedCounters {
			cntIDByCode[c.Code] = c.ID
		}
		fw := "v1.0.0-sim"
		for _, code := range simCounters {
			cid := cntIDByCode[code]
			uid := "esp32-" + string(code[0]+'a'-'A') + code[1:] + "-01"
			dev := &domain.IoTDevice{
				ID:              uuid.New(),
				BranchID:        branch.ID,
				DeviceUID:       uid,
				DeviceType:      domain.DeviceCounterDisplay,
				CounterID:       &cid,
				AuthSecretHash:  string(deviceSecretHash),
				Status:          domain.DeviceOffline,
				FirmwareVersion: &fw,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			if err := deviceRepo.UpsertByUID(ctx, dev); err != nil {
				return err
			}
		}
		kioskSim := &domain.IoTDevice{
			ID:              uuid.New(),
			BranchID:        branch.ID,
			DeviceUID:       "kiosk-sim-01",
			DeviceType:      domain.DeviceKioskPrinter,
			AuthSecretHash:  string(deviceSecretHash),
			Status:          domain.DeviceOffline,
			FirmwareVersion: &fw,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := deviceRepo.UpsertByUID(ctx, kioskSim); err != nil {
			return err
		}
	}
	return nil
}

func ensureBranch(ctx context.Context, repo *postgres.BranchRepo, code, name, address string) (*domain.Branch, error) {
	existing, err := repo.FindByCode(ctx, code)
	if err == nil {
		return existing, nil
	}
	var appErr *domain.AppError
	if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeNotFound {
		return nil, err
	}

	now := time.Now().UTC()
	b := &domain.Branch{
		ID:                    uuid.New(),
		Code:                  code,
		Name:                  name,
		Address:               address,
		Timezone:              "Asia/Jakarta",
		MaxRecall:             3,
		RecallCooldownSeconds: 10,
		RequeueGraceMinutes:   60,
		IsActive:              true,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := repo.Create(ctx, b); err != nil {
		return nil, err
	}
	return b, nil
}

func ensureUser(
	ctx context.Context,
	repo *postgres.UserRepo,
	branchID *uuid.UUID,
	username, fullName, password string,
	role domain.Role,
) error {
	_, err := repo.FindByUsername(ctx, username)
	if err == nil {
		return nil
	}
	var appErr *domain.AppError
	if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeNotFound {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	return repo.Create(ctx, &domain.User{
		ID:           uuid.New(),
		BranchID:     branchID,
		Username:     username,
		FullName:     fullName,
		PasswordHash: string(hash),
		Role:         role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
}
