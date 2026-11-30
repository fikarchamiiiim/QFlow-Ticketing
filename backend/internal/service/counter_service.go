package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

// CreateCounterInput holds fields to create a counter and its service mappings.
type CreateCounterInput struct {
	Code           string
	Name           string
	Status         *domain.CounterStatus
	AssignedUserID *uuid.UUID
	ServiceIDs     []uuid.UUID
}

// UpdateCounterInput holds fields to update a counter.
type UpdateCounterInput struct {
	Code              *string
	Name              *string
	Status            *domain.CounterStatus
	AssignedUserID    *uuid.UUID
	HasAssignedUserID bool
	ServiceIDs        []uuid.UUID
	HasServiceIDs     bool
}

// CounterService manages counters, service assignments, and operational statuses.
type CounterService struct {
	branches domain.BranchRepository
	counters domain.CounterRepository
	services domain.ServiceRepository
	users    domain.UserRepository
	events   domain.EventPublisher
}

func NewCounterService(
	branches domain.BranchRepository,
	counters domain.CounterRepository,
	services domain.ServiceRepository,
	users domain.UserRepository,
) *CounterService {
	return &CounterService{
		branches: branches,
		counters: counters,
		services: services,
		users:    users,
	}
}

// SetEventPublisher wires an optional EventPublisher for counter status broadcasts.
func (s *CounterService) SetEventPublisher(events domain.EventPublisher) {
	s.events = events
}

func (s *CounterService) ListByBranch(ctx context.Context, actor *domain.Actor, branchID uuid.UUID) ([]domain.Counter, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}
	return s.counters.ListByBranch(ctx, branchID)
}

func (s *CounterService) Create(ctx context.Context, actor *domain.Actor, branchID uuid.UUID, in CreateCounterInput) (*domain.Counter, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can create counters")
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}

	code := strings.ToUpper(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	if code == "" || len(code) > 20 {
		return nil, domain.ErrValidation("counter code must be 1..20 characters", map[string]any{"field": "code"})
	}
	if name == "" || len(name) > 80 {
		return nil, domain.ErrValidation("counter name must be 1..80 characters", map[string]any{"field": "name"})
	}

	status := domain.CounterStatusClosed
	if in.Status != nil {
		if !in.Status.IsValid() {
			return nil, domain.ErrValidation("invalid counter status", map[string]any{"field": "status"})
		}
		status = *in.Status
	}

	if err := s.validateAssignedUser(ctx, branchID, in.AssignedUserID); err != nil {
		return nil, err
	}

	dedupServices, err := s.validateBranchServices(ctx, branchID, in.ServiceIDs)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	counter := &domain.Counter{
		ID:             uuid.New(),
		BranchID:       branchID,
		Code:           code,
		Name:           name,
		Status:         status,
		AssignedUserID: in.AssignedUserID,
		ServiceIDs:     dedupServices,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.counters.Create(ctx, counter, dedupServices); err != nil {
		return nil, err
	}
	return counter, nil
}

func (s *CounterService) Update(ctx context.Context, actor *domain.Actor, counterID uuid.UUID, in UpdateCounterInput) (*domain.Counter, error) {
	counter, err := s.counters.FindByID(ctx, counterID)
	if err != nil {
		return nil, err
	}
	if err := ensureBranchAccess(actor, counter.BranchID); err != nil {
		return nil, err
	}

	// counter_staff may only toggle status on an unassigned counter or one assigned to them.
	if actor.Role == domain.RoleCounterStaff {
		if in.Code != nil || in.Name != nil || in.HasAssignedUserID || in.AssignedUserID != nil || in.HasServiceIDs {
			return nil, domain.ErrForbidden("counter_staff can only update counter status")
		}
		if counter.AssignedUserID != nil && (actor.UserID == nil || *counter.AssignedUserID != *actor.UserID) {
			return nil, domain.ErrForbidden("counter is assigned to another staff member")
		}
	} else if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("insufficient role to update counter")
	}

	if in.Code != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Code))
		if code == "" || len(code) > 20 {
			return nil, domain.ErrValidation("counter code must be 1..20 characters", map[string]any{"field": "code"})
		}
		counter.Code = code
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 80 {
			return nil, domain.ErrValidation("counter name must be 1..80 characters", map[string]any{"field": "name"})
		}
		counter.Name = name
	}
	prevStatus := counter.Status
	if in.Status != nil {
		if !in.Status.IsValid() {
			return nil, domain.ErrValidation("invalid counter status", map[string]any{"field": "status"})
		}
		counter.Status = *in.Status
	}
	if in.HasAssignedUserID || in.AssignedUserID != nil {
		if err := s.validateAssignedUser(ctx, counter.BranchID, in.AssignedUserID); err != nil {
			return nil, err
		}
		counter.AssignedUserID = in.AssignedUserID
	}

	var serviceIDs []uuid.UUID
	if in.HasServiceIDs {
		serviceIDs, err = s.validateBranchServices(ctx, counter.BranchID, in.ServiceIDs)
		if err != nil {
			return nil, err
		}
	}

	counter.UpdatedAt = time.Now().UTC()
	if err := s.counters.Update(ctx, counter, serviceIDs, in.HasServiceIDs); err != nil {
		return nil, err
	}

	if s.events != nil && counter.Status != prevStatus {
		allCounters, listErr := s.counters.ListByBranch(ctx, counter.BranchID)
		activeCount := 0
		if listErr == nil {
			for _, c := range allCounters {
				if c.Status == domain.CounterStatusOpen {
					activeCount++
				}
			}
		}
		rooms := []string{
			"branch:" + counter.BranchID.String() + ":display",
			"branch:" + counter.BranchID.String() + ":staff",
		}
		_ = s.events.PublishBranchEvent(ctx, counter.BranchID, rooms, domain.EventEnvelope{
			EventID:   "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
			Type:      domain.EventCounterStatusChanged,
			BranchID:  counter.BranchID.String(),
			Timestamp: time.Now(),
			Version:   1,
			Payload: map[string]any{
				"counter_id":            counter.ID,
				"counter_code":          counter.Code,
				"status":                counter.Status,
				"active_counters_count": activeCount,
			},
		})
	}
	return counter, nil
}

func (s *CounterService) validateAssignedUser(ctx context.Context, branchID uuid.UUID, userID *uuid.UUID) error {
	if userID == nil {
		return nil
	}
	user, err := s.users.FindByID(ctx, *userID)
	if err != nil {
		return domain.ErrValidation("assigned user does not exist", map[string]any{"field": "assigned_user_id"})
	}
	if user.BranchID != nil && *user.BranchID != branchID {
		return domain.ErrValidation("assigned user belongs to a different branch", map[string]any{"field": "assigned_user_id"})
	}
	return nil
}

func (s *CounterService) validateBranchServices(ctx context.Context, branchID uuid.UUID, rawIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(rawIDs) == 0 {
		return []uuid.UUID{}, nil
	}
	seen := make(map[uuid.UUID]struct{}, len(rawIDs))
	unique := make([]uuid.UUID, 0, len(rawIDs))
	for _, id := range rawIDs {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
	}

	found, err := s.services.FindByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	if len(found) != len(unique) {
		return nil, domain.ErrValidation("one or more service_ids do not exist", map[string]any{"field": "service_ids"})
	}
	for _, svc := range found {
		if svc.BranchID != branchID {
			return nil, domain.ErrValidation("all service_ids must belong to the same branch", map[string]any{
				"field":      "service_ids",
				"service_id": svc.ID,
			})
		}
	}
	return unique, nil
}
