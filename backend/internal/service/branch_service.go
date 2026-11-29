package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

// CreateBranchInput contains parameters to create a new branch.
type CreateBranchInput struct {
	Code                  string
	Name                  string
	Address               string
	Timezone              string
	MaxRecall             *int
	RecallCooldownSeconds *int
	RequeueGraceMinutes   *int
	IsActive              *bool
}

// UpdateBranchInput contains partial fields to update a branch.
type UpdateBranchInput struct {
	Code                  *string
	Name                  *string
	Address               *string
	Timezone              *string
	MaxRecall             *int
	RecallCooldownSeconds *int
	RequeueGraceMinutes   *int
	IsActive              *bool
}

// BranchService manages branch master data and configuration rules.
type BranchService struct {
	branches domain.BranchRepository
}

func NewBranchService(branches domain.BranchRepository) *BranchService {
	return &BranchService{branches: branches}
}

func (s *BranchService) List(ctx context.Context, actor *domain.Actor) ([]domain.Branch, error) {
	if actor != nil && actor.Role != domain.RoleSuperAdmin {
		if actor.BranchID == nil {
			return nil, domain.ErrForbidden("actor has no assigned branch")
		}
		branch, err := s.branches.FindByID(ctx, *actor.BranchID)
		if err != nil {
			return nil, err
		}
		return []domain.Branch{*branch}, nil
	}
	return s.branches.List(ctx)
}

func (s *BranchService) GetByID(ctx context.Context, actor *domain.Actor, branchID uuid.UUID) (*domain.Branch, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	return s.branches.FindByID(ctx, branchID)
}

func (s *BranchService) Create(ctx context.Context, actor *domain.Actor, in CreateBranchInput) (*domain.Branch, error) {
	if actor != nil && actor.Role != domain.RoleSuperAdmin {
		return nil, domain.ErrForbidden("only super_admin can create branches")
	}

	code := strings.ToUpper(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	if code == "" || len(code) > 20 {
		return nil, domain.ErrValidation("branch code must be 1..20 characters", map[string]any{"field": "code"})
	}
	if name == "" || len(name) > 120 {
		return nil, domain.ErrValidation("branch name must be 1..120 characters", map[string]any{"field": "name"})
	}

	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, domain.ErrValidation("invalid IANA timezone", map[string]any{"field": "timezone", "value": tz})
	}

	maxRecall := 3
	if in.MaxRecall != nil {
		maxRecall = *in.MaxRecall
	}
	cooldown := 10
	if in.RecallCooldownSeconds != nil {
		cooldown = *in.RecallCooldownSeconds
	}
	requeueGrace := 60
	if in.RequeueGraceMinutes != nil {
		requeueGrace = *in.RequeueGraceMinutes
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	if err := validateBranchNumbers(maxRecall, cooldown, requeueGrace); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	branch := &domain.Branch{
		ID:                    uuid.New(),
		Code:                  code,
		Name:                  name,
		Address:               strings.TrimSpace(in.Address),
		Timezone:              tz,
		MaxRecall:             maxRecall,
		RecallCooldownSeconds: cooldown,
		RequeueGraceMinutes:   requeueGrace,
		IsActive:              isActive,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := s.branches.Create(ctx, branch); err != nil {
		return nil, err
	}
	return branch, nil
}

func (s *BranchService) Update(ctx context.Context, actor *domain.Actor, branchID uuid.UUID, in UpdateBranchInput) (*domain.Branch, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can update branches")
	}
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}

	branch, err := s.branches.FindByID(ctx, branchID)
	if err != nil {
		return nil, err
	}

	if in.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Code))
		if code == "" || len(code) > 20 {
			return nil, domain.ErrValidation("branch code must be 1..20 characters", map[string]any{"field": "code"})
		}
		branch.Code = code
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 120 {
			return nil, domain.ErrValidation("branch name must be 1..120 characters", map[string]any{"field": "name"})
		}
		branch.Name = name
	}
	if in.Address != nil {
		branch.Address = strings.TrimSpace(*in.Address)
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, domain.ErrValidation("invalid IANA timezone", map[string]any{"field": "timezone", "value": tz})
		}
		branch.Timezone = tz
	}
	if in.MaxRecall != nil {
		branch.MaxRecall = *in.MaxRecall
	}
	if in.RecallCooldownSeconds != nil {
		branch.RecallCooldownSeconds = *in.RecallCooldownSeconds
	}
	if in.RequeueGraceMinutes != nil {
		branch.RequeueGraceMinutes = *in.RequeueGraceMinutes
	}
	if in.IsActive != nil {
		branch.IsActive = *in.IsActive
	}

	if err := validateBranchNumbers(branch.MaxRecall, branch.RecallCooldownSeconds, branch.RequeueGraceMinutes); err != nil {
		return nil, err
	}

	branch.UpdatedAt = time.Now().UTC()
	if err := s.branches.Update(ctx, branch); err != nil {
		return nil, err
	}
	return branch, nil
}

func validateBranchNumbers(maxRecall, cooldown, requeueGrace int) error {
	if maxRecall < 1 {
		return domain.ErrValidation("max_recall must be >= 1", map[string]any{"field": "max_recall"})
	}
	if cooldown < 0 {
		return domain.ErrValidation("recall_cooldown_seconds must be >= 0", map[string]any{"field": "recall_cooldown_seconds"})
	}
	if requeueGrace < 1 {
		return domain.ErrValidation("requeue_grace_minutes must be >= 1", map[string]any{"field": "requeue_grace_minutes"})
	}
	return nil
}

func ensureBranchAccess(actor *domain.Actor, branchID uuid.UUID) error {
	if actor == nil {
		return domain.ErrUnauthorized("authentication required")
	}
	if actor.Role == domain.RoleSuperAdmin {
		return nil
	}
	if actor.BranchID == nil || *actor.BranchID != branchID {
		return domain.ErrForbidden("cross-branch access is denied")
	}
	return nil
}
