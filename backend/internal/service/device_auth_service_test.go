package service

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type stubDeviceAuthRepo struct {
	dev   *domain.IoTDevice
	calls atomic.Int32
}

func (r *stubDeviceAuthRepo) ListByBranch(context.Context, uuid.UUID) ([]domain.IoTDevice, error) {
	return nil, nil
}
func (r *stubDeviceAuthRepo) FindByID(context.Context, uuid.UUID) (*domain.IoTDevice, error) {
	return nil, domain.ErrNotFound("not found")
}
func (r *stubDeviceAuthRepo) FindByUID(_ context.Context, uid string) (*domain.IoTDevice, error) {
	r.calls.Add(1)
	if r.dev != nil && r.dev.DeviceUID == uid {
		cp := *r.dev
		return &cp, nil
	}
	return nil, domain.ErrNotFound("unknown")
}
func (r *stubDeviceAuthRepo) Create(context.Context, *domain.IoTDevice) error { return nil }
func (r *stubDeviceAuthRepo) UpdateSecretHash(context.Context, uuid.UUID, string, time.Time) error {
	return nil
}
func (r *stubDeviceAuthRepo) UpdatePresence(context.Context, string, domain.DeviceStatus, time.Time, *string, map[string]any) error {
	return nil
}
func (r *stubDeviceAuthRepo) UpsertByUID(context.Context, *domain.IoTDevice) error { return nil }

func TestDeviceAuthServiceCacheAndInvalidation(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("dev-secret-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt hash: %v", err)
	}

	repo := &stubDeviceAuthRepo{
		dev: &domain.IoTDevice{
			ID:             uuid.New(),
			BranchID:       uuid.New(),
			DeviceUID:      "display-pusat-01",
			DeviceType:     domain.DeviceDisplayWeb,
			AuthSecretHash: string(hash),
		},
	}

	svc := NewDeviceAuthService(repo)
	ctx := context.Background()

	actor1, err := svc.AuthenticateDeviceToken(ctx, "display-pusat-01:dev-secret-123")
	if err != nil {
		t.Fatalf("first auth failed: %v", err)
	}
	if actor1.Role != domain.RoleDisplayDevice || !actor1.IsDevice {
		t.Fatalf("unexpected actor: %+v", actor1)
	}
	if repo.calls.Load() != 1 {
		t.Fatalf("expected 1 repo call, got %d", repo.calls.Load())
	}

	// Second call with same secret should hit cache.
	actor2, err := svc.AuthenticateDeviceToken(ctx, "display-pusat-01:dev-secret-123")
	if err != nil {
		t.Fatalf("cached auth failed: %v", err)
	}
	if actor2.Username != "display-pusat-01" {
		t.Fatalf("unexpected cached username: %s", actor2.Username)
	}
	if repo.calls.Load() != 1 {
		t.Fatalf("expected cached hit without repo call, got %d", repo.calls.Load())
	}

	// Wrong secret must not match cached entry and must return unauthorized.
	if _, err := svc.AuthenticateDeviceToken(ctx, "display-pusat-01:wrong-secret"); err == nil {
		t.Fatal("expected error for wrong secret")
	}
	if repo.calls.Load() != 2 {
		t.Fatalf("expected fallback repo check on wrong secret, got %d", repo.calls.Load())
	}

	// Invalidate forces a fresh lookup even for the valid secret.
	svc.Invalidate("display-pusat-01")
	if _, err := svc.AuthenticateDeviceToken(ctx, "display-pusat-01:dev-secret-123"); err != nil {
		t.Fatalf("auth after invalidate failed: %v", err)
	}
	if repo.calls.Load() != 3 {
		t.Fatalf("expected repo lookup after invalidate, got %d", repo.calls.Load())
	}
}
