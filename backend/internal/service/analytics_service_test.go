package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

type stubAnalyticsRepo struct {
	lastFrom time.Time
	lastTo   time.Time
	summary  *domain.AnalyticsSummary
}

func (r *stubAnalyticsRepo) GetSummary(_ context.Context, branchID uuid.UUID, _ string, fromDate, toDate time.Time) (*domain.AnalyticsSummary, error) {
	r.lastFrom = fromDate
	r.lastTo = toDate
	if r.summary != nil {
		return r.summary, nil
	}
	return &domain.AnalyticsSummary{
		BranchID: branchID,
		From:     fromDate.Format("2006-01-02"),
		To:       toDate.Format("2006-01-02"),
	}, nil
}

func (r *stubAnalyticsRepo) ListExportRows(_ context.Context, _ uuid.UUID, fromDate, toDate time.Time) ([]domain.TicketExportRow, error) {
	r.lastFrom = fromDate
	r.lastTo = toDate
	return nil, nil
}

func TestAnalyticsService_ValidationAndIsolation(t *testing.T) {
	branchA := domain.Branch{ID: uuid.New(), Code: "RS-A", Name: "RS A", Timezone: "Asia/Jakarta"}
	branchB := domain.Branch{ID: uuid.New(), Code: "RS-B", Name: "RS B", Timezone: "Asia/Jakarta"}

	bRepo := newStubBranchRepo(branchA, branchB)
	aRepo := &stubAnalyticsRepo{}
	svc := NewAnalyticsService(bRepo, aRepo)
	svc.now = func() time.Time { return time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC) }

	adminA := &domain.Actor{Role: domain.RoleBranchAdmin, BranchID: &branchA.ID}
	staffA := &domain.Actor{Role: domain.RoleCounterStaff, BranchID: &branchA.ID}
	super := &domain.Actor{Role: domain.RoleSuperAdmin}

	t.Run("default date range uses branch local today", func(t *testing.T) {
		sum, err := svc.GetSummary(context.Background(), adminA, branchA.ID, "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sum.From != "2026-11-29" || sum.To != "2026-11-29" {
			t.Fatalf("expected 2026-11-29..2026-11-29, got %s..%s", sum.From, sum.To)
		}
	})

	t.Run("reject from > to", func(t *testing.T) {
		_, err := svc.GetSummary(context.Background(), adminA, branchA.ID, "2026-11-30", "2026-11-28")
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeValidation {
			t.Fatalf("expected VALIDATION_ERROR, got %v", err)
		}
	})

	t.Run("reject invalid date format", func(t *testing.T) {
		_, err := svc.GetSummary(context.Background(), adminA, branchA.ID, "29-11-2026", "")
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeValidation {
			t.Fatalf("expected VALIDATION_ERROR, got %v", err)
		}
	})

	t.Run("reject cross-branch access for branch_admin", func(t *testing.T) {
		_, err := svc.GetSummary(context.Background(), adminA, branchB.ID, "", "")
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeForbidden {
			t.Fatalf("expected FORBIDDEN, got %v", err)
		}
	})

	t.Run("reject counter_staff role", func(t *testing.T) {
		_, err := svc.GetSummary(context.Background(), staffA, branchA.ID, "", "")
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeForbidden {
			t.Fatalf("expected FORBIDDEN, got %v", err)
		}
	})

	t.Run("super_admin can query any branch", func(t *testing.T) {
		if _, err := svc.GetSummary(context.Background(), super, branchB.ID, "2026-11-01", "2026-11-29"); err != nil {
			t.Fatalf("expected super_admin to succeed, got %v", err)
		}
	})

	t.Run("reject date range > 366 days", func(t *testing.T) {
		_, err := svc.GetSummary(context.Background(), super, branchA.ID, "2025-01-01", "2026-11-29")
		var appErr *domain.AppError
		if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeValidation {
			t.Fatalf("expected VALIDATION_ERROR, got %v", err)
		}
	})
}
