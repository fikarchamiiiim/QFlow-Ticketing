package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// CreateUserInput holds fields to create a staff or admin user.
type CreateUserInput struct {
	BranchID *uuid.UUID
	Username string
	FullName string
	Password string
	Role     domain.Role
	IsActive *bool
}

// UserService manages staff and admin user accounts with branch isolation.
type UserService struct {
	users    domain.UserRepository
	branches domain.BranchRepository
}

func NewUserService(users domain.UserRepository, branches domain.BranchRepository) *UserService {
	return &UserService{
		users:    users,
		branches: branches,
	}
}

func (s *UserService) List(ctx context.Context, actor *domain.Actor, filterBranchID *uuid.UUID) ([]domain.User, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role == domain.RoleSuperAdmin {
		return s.users.List(ctx, filterBranchID)
	}
	if actor.Role != domain.RoleBranchAdmin || actor.BranchID == nil {
		return nil, domain.ErrForbidden("insufficient permissions to list users")
	}
	if filterBranchID != nil && *filterBranchID != *actor.BranchID {
		return nil, domain.ErrForbidden("cross-branch user listing is denied")
	}
	return s.users.List(ctx, actor.BranchID)
}

func (s *UserService) Create(ctx context.Context, actor *domain.Actor, in CreateUserInput) (*domain.User, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can create users")
	}

	username := strings.TrimSpace(in.Username)
	fullName := strings.TrimSpace(in.FullName)
	if username == "" || len(username) > 60 {
		return nil, domain.ErrValidation("username must be 1..60 characters", map[string]any{"field": "username"})
	}
	if fullName == "" || len(fullName) > 120 {
		return nil, domain.ErrValidation("full_name must be 1..120 characters", map[string]any{"field": "full_name"})
	}
	if len(in.Password) < 6 || len(in.Password) > 72 {
		return nil, domain.ErrValidation("password must be 6..72 characters", map[string]any{"field": "password"})
	}

	switch in.Role {
	case domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff:
	default:
		return nil, domain.ErrValidation("role must be super_admin, branch_admin, or counter_staff", map[string]any{"field": "role"})
	}

	targetBranchID := in.BranchID
	if actor.Role == domain.RoleBranchAdmin {
		if in.Role == domain.RoleSuperAdmin {
			return nil, domain.ErrForbidden("branch_admin cannot create super_admin users")
		}
		if actor.BranchID == nil {
			return nil, domain.ErrForbidden("branch_admin has no assigned branch")
		}
		if targetBranchID != nil && *targetBranchID != *actor.BranchID {
			return nil, domain.ErrForbidden("branch_admin cannot create users in another branch")
		}
		targetBranchID = actor.BranchID
	}

	if in.Role == domain.RoleSuperAdmin {
		targetBranchID = nil
	} else {
		if targetBranchID == nil {
			return nil, domain.ErrValidation("branch_id is required for non-super_admin users", map[string]any{"field": "branch_id"})
		}
		if _, err := s.branches.FindByID(ctx, *targetBranchID); err != nil {
			return nil, domain.ErrValidation("branch_id does not exist", map[string]any{"field": "branch_id"})
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash user password: %w", err)
	}

	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	now := time.Now().UTC()
	user := &domain.User{
		ID:           uuid.New(),
		BranchID:     targetBranchID,
		Username:     username,
		FullName:     fullName,
		PasswordHash: string(hash),
		Role:         in.Role,
		IsActive:     isActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}
