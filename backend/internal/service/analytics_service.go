package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

// AnalyticsService provides branch SLA analytics and CSV export data with branch isolation.
type AnalyticsService struct {
	branches  domain.BranchRepository
	analytics domain.AnalyticsRepository
	now       func() time.Time
}

func NewAnalyticsService(branches domain.BranchRepository, analytics domain.AnalyticsRepository) *AnalyticsService {
	return &AnalyticsService{
		branches:  branches,
		analytics: analytics,
		now:       time.Now,
	}
}

func (s *AnalyticsService) GetSummary(
	ctx context.Context,
	actor *domain.Actor,
	branchID uuid.UUID,
	fromStr, toStr string,
) (*domain.AnalyticsSummary, error) {
	if err := ensureAnalyticsAdmin(actor, branchID); err != nil {
		return nil, err
	}
	branch, err := s.branches.FindByID(ctx, branchID)
	if err != nil {
		return nil, err
	}
	fromDate, toDate, err := s.resolveDateRange(branch.Timezone, fromStr, toStr)
	if err != nil {
		return nil, err
	}
	return s.analytics.GetSummary(ctx, branch.ID, branch.Timezone, fromDate, toDate)
}

func (s *AnalyticsService) ListExportRows(
	ctx context.Context,
	actor *domain.Actor,
	branchID uuid.UUID,
	fromStr, toStr string,
) (*domain.Branch, string, string, []domain.TicketExportRow, error) {
	if err := ensureAnalyticsAdmin(actor, branchID); err != nil {
		return nil, "", "", nil, err
	}
	branch, err := s.branches.FindByID(ctx, branchID)
	if err != nil {
		return nil, "", "", nil, err
	}
	fromDate, toDate, err := s.resolveDateRange(branch.Timezone, fromStr, toStr)
	if err != nil {
		return nil, "", "", nil, err
	}
	rows, err := s.analytics.ListExportRows(ctx, branch.ID, fromDate, toDate)
	if err != nil {
		return nil, "", "", nil, err
	}
	return branch, fromDate.Format("2006-01-02"), toDate.Format("2006-01-02"), rows, nil
}

func (s *AnalyticsService) resolveDateRange(tz, fromStr, toStr string) (time.Time, time.Time, error) {
	_, today, err := BranchLocalDate(s.now(), tz)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	fromDate := today
	if trimmed := strings.TrimSpace(fromStr); trimmed != "" {
		parsed, err := time.Parse("2006-01-02", trimmed)
		if err != nil {
			return time.Time{}, time.Time{}, domain.ErrValidation("invalid 'from' date (expected YYYY-MM-DD)", map[string]any{"field": "from"})
		}
		fromDate = parsed
	}

	toDate := today
	if trimmed := strings.TrimSpace(toStr); trimmed != "" {
		parsed, err := time.Parse("2006-01-02", trimmed)
		if err != nil {
			return time.Time{}, time.Time{}, domain.ErrValidation("invalid 'to' date (expected YYYY-MM-DD)", map[string]any{"field": "to"})
		}
		toDate = parsed
	}

	if fromDate.After(toDate) {
		return time.Time{}, time.Time{}, domain.ErrValidation("'from' date must not be after 'to' date", map[string]any{
			"from": fromDate.Format("2006-01-02"),
			"to":   toDate.Format("2006-01-02"),
		})
	}
	if toDate.Sub(fromDate) > 366*24*time.Hour {
		return time.Time{}, time.Time{}, domain.ErrValidation("date range must not exceed 366 days", map[string]any{
			"max_days": 366,
		})
	}
	return fromDate, toDate, nil
}

func ensureAnalyticsAdmin(actor *domain.Actor, branchID uuid.UUID) error {
	if actor == nil {
		return domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return domain.ErrForbidden("only admins can access analytics")
	}
	return ensureBranchAccess(actor, branchID)
}
