package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

// CreateServiceInput holds fields to create a branch service.
type CreateServiceInput struct {
	Code               string
	Name               string
	Prefix             string
	AvgServiceSeconds  *int
	PriorityRatioLimit *int
	OpenTime           string
	CloseTime          string
	IsActive           *bool
}

// UpdateServiceInput holds fields to update an existing service.
type UpdateServiceInput struct {
	Code               *string
	Name               *string
	Prefix             *string
	AvgServiceSeconds  *int
	PriorityRatioLimit *int
	OpenTime           *string
	CloseTime          *string
	IsActive           *bool
}

// ServiceCatalogService manages services/departments per branch.
type ServiceCatalogService struct {
	branches domain.BranchRepository
	services domain.ServiceRepository
}

func NewServiceCatalogService(branches domain.BranchRepository, services domain.ServiceRepository) *ServiceCatalogService {
	return &ServiceCatalogService{
		branches: branches,
		services: services,
	}
}

func (s *ServiceCatalogService) ListByBranch(ctx context.Context, actor *domain.Actor, branchID uuid.UUID) ([]domain.Service, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}
	return s.services.ListByBranch(ctx, branchID)
}

func (s *ServiceCatalogService) Create(ctx context.Context, actor *domain.Actor, branchID uuid.UUID, in CreateServiceInput) (*domain.Service, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can create services")
	}
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}

	code := strings.ToUpper(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	prefix := strings.ToUpper(strings.TrimSpace(in.Prefix))
	if code == "" || len(code) > 30 {
		return nil, domain.ErrValidation("service code must be 1..30 characters", map[string]any{"field": "code"})
	}
	if name == "" || len(name) > 120 {
		return nil, domain.ErrValidation("service name must be 1..120 characters", map[string]any{"field": "name"})
	}
	if prefix == "" || len(prefix) > 5 {
		return nil, domain.ErrValidation("service prefix must be 1..5 characters", map[string]any{"field": "prefix"})
	}

	openStr := in.OpenTime
	if strings.TrimSpace(openStr) == "" {
		openStr = "07:00:00"
	}
	closeStr := in.CloseTime
	if strings.TrimSpace(closeStr) == "" {
		closeStr = "17:00:00"
	}
	normOpen, normClose, err := validateTimeWindow(openStr, closeStr)
	if err != nil {
		return nil, err
	}

	avgSeconds := 300
	if in.AvgServiceSeconds != nil {
		avgSeconds = *in.AvgServiceSeconds
	}
	ratioLimit := 2
	if in.PriorityRatioLimit != nil {
		ratioLimit = *in.PriorityRatioLimit
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	if err := validateServiceNumbers(avgSeconds, ratioLimit); err != nil {
		return nil, err
	}

	dup, err := s.services.ExistsCodeOrPrefix(ctx, branchID, code, prefix, nil)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, domain.ErrConflict("service code or prefix already exists in branch", map[string]any{
			"code":   code,
			"prefix": prefix,
		})
	}

	now := time.Now().UTC()
	svc := &domain.Service{
		ID:                 uuid.New(),
		BranchID:           branchID,
		Code:               code,
		Name:               name,
		Prefix:             prefix,
		AvgServiceSeconds:  avgSeconds,
		PriorityRatioLimit: ratioLimit,
		OpenTime:           normOpen,
		CloseTime:          normClose,
		IsActive:           isActive,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := s.services.Create(ctx, svc); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *ServiceCatalogService) Update(ctx context.Context, actor *domain.Actor, serviceID uuid.UUID, in UpdateServiceInput) (*domain.Service, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can update services")
	}
	svc, err := s.services.FindByID(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	if err := ensureBranchAccess(actor, svc.BranchID); err != nil {
		return nil, err
	}

	if in.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Code))
		if code == "" || len(code) > 30 {
			return nil, domain.ErrValidation("service code must be 1..30 characters", map[string]any{"field": "code"})
		}
		svc.Code = code
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 120 {
			return nil, domain.ErrValidation("service name must be 1..120 characters", map[string]any{"field": "name"})
		}
		svc.Name = name
	}
	if in.Prefix != nil {
		prefix := strings.ToUpper(strings.TrimSpace(*in.Prefix))
		if prefix == "" || len(prefix) > 5 {
			return nil, domain.ErrValidation("service prefix must be 1..5 characters", map[string]any{"field": "prefix"})
		}
		svc.Prefix = prefix
	}
	if in.AvgServiceSeconds != nil {
		svc.AvgServiceSeconds = *in.AvgServiceSeconds
	}
	if in.PriorityRatioLimit != nil {
		svc.PriorityRatioLimit = *in.PriorityRatioLimit
	}
	if in.OpenTime != nil {
		svc.OpenTime = *in.OpenTime
	}
	if in.CloseTime != nil {
		svc.CloseTime = *in.CloseTime
	}
	if in.IsActive != nil {
		svc.IsActive = *in.IsActive
	}

	if err := validateServiceNumbers(svc.AvgServiceSeconds, svc.PriorityRatioLimit); err != nil {
		return nil, err
	}
	normOpen, normClose, err := validateTimeWindow(svc.OpenTime, svc.CloseTime)
	if err != nil {
		return nil, err
	}
	svc.OpenTime = normOpen
	svc.CloseTime = normClose

	dup, err := s.services.ExistsCodeOrPrefix(ctx, svc.BranchID, svc.Code, svc.Prefix, &svc.ID)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, domain.ErrConflict("service code or prefix already exists in branch", map[string]any{
			"code":   svc.Code,
			"prefix": svc.Prefix,
		})
	}

	svc.UpdatedAt = time.Now().UTC()
	if err := s.services.Update(ctx, svc); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *ServiceCatalogService) Deactivate(ctx context.Context, actor *domain.Actor, serviceID uuid.UUID) (*domain.Service, error) {
	inactive := false
	return s.Update(ctx, actor, serviceID, UpdateServiceInput{IsActive: &inactive})
}

func validateServiceNumbers(avgSeconds, ratioLimit int) error {
	if avgSeconds <= 0 {
		return domain.ErrValidation("avg_service_seconds must be > 0", map[string]any{"field": "avg_service_seconds"})
	}
	if ratioLimit < 1 {
		return domain.ErrValidation("priority_ratio_limit must be >= 1", map[string]any{"field": "priority_ratio_limit"})
	}
	return nil
}

func validateTimeWindow(openStr, closeStr string) (string, string, error) {
	openT, err := parseClockTime(openStr)
	if err != nil {
		return "", "", domain.ErrValidation("invalid open_time format (use HH:MM or HH:MM:SS)", map[string]any{"field": "open_time"})
	}
	closeT, err := parseClockTime(closeStr)
	if err != nil {
		return "", "", domain.ErrValidation("invalid close_time format (use HH:MM or HH:MM:SS)", map[string]any{"field": "close_time"})
	}
	if !closeT.After(openT) {
		return "", "", domain.ErrValidation("close_time must be after open_time", map[string]any{
			"open_time":  openT.Format("15:04:05"),
			"close_time": closeT.Format("15:04:05"),
		})
	}
	return openT.Format("15:04:05"), closeT.Format("15:04:05"), nil
}

func parseClockTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if t, err := time.Parse("15:04:05", s); err == nil {
		return t, nil
	}
	return time.Parse("15:04", s)
}
