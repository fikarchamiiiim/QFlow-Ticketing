package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

type stubBranchRepo struct {
	branches map[uuid.UUID]domain.Branch
}

func newStubBranchRepo(list ...domain.Branch) *stubBranchRepo {
	m := make(map[uuid.UUID]domain.Branch, len(list))
	for _, b := range list {
		m[b.ID] = b
	}
	return &stubBranchRepo{branches: m}
}

func (r *stubBranchRepo) List(_ context.Context) ([]domain.Branch, error) {
	out := make([]domain.Branch, 0, len(r.branches))
	for _, b := range r.branches {
		out = append(out, b)
	}
	return out, nil
}

func (r *stubBranchRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Branch, error) {
	b, ok := r.branches[id]
	if !ok {
		return nil, domain.ErrNotFound("branch not found")
	}
	cp := b
	return &cp, nil
}

func (r *stubBranchRepo) FindByCode(_ context.Context, code string) (*domain.Branch, error) {
	for _, b := range r.branches {
		if b.Code == code {
			cp := b
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound("branch not found")
}

func (r *stubBranchRepo) Create(_ context.Context, branch *domain.Branch) error {
	r.branches[branch.ID] = *branch
	return nil
}

func (r *stubBranchRepo) Update(_ context.Context, branch *domain.Branch) error {
	r.branches[branch.ID] = *branch
	return nil
}

type stubServiceRepo struct {
	services map[uuid.UUID]domain.Service
}

func newStubServiceRepo(list ...domain.Service) *stubServiceRepo {
	m := make(map[uuid.UUID]domain.Service, len(list))
	for _, s := range list {
		m[s.ID] = s
	}
	return &stubServiceRepo{services: m}
}

func (r *stubServiceRepo) ListByBranch(_ context.Context, branchID uuid.UUID) ([]domain.Service, error) {
	var out []domain.Service
	for _, s := range r.services {
		if s.BranchID == branchID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *stubServiceRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Service, error) {
	s, ok := r.services[id]
	if !ok {
		return nil, domain.ErrNotFound("service not found")
	}
	cp := s
	return &cp, nil
}

func (r *stubServiceRepo) FindByIDs(_ context.Context, ids []uuid.UUID) ([]domain.Service, error) {
	var out []domain.Service
	for _, id := range ids {
		if s, ok := r.services[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *stubServiceRepo) ExistsCodeOrPrefix(_ context.Context, branchID uuid.UUID, code, prefix string, excludeID *uuid.UUID) (bool, error) {
	for _, s := range r.services {
		if s.BranchID != branchID {
			continue
		}
		if excludeID != nil && s.ID == *excludeID {
			continue
		}
		if s.Code == code || s.Prefix == prefix {
			return true, nil
		}
	}
	return false, nil
}

func (r *stubServiceRepo) Create(_ context.Context, svc *domain.Service) error {
	r.services[svc.ID] = *svc
	return nil
}

func (r *stubServiceRepo) Update(_ context.Context, svc *domain.Service) error {
	r.services[svc.ID] = *svc
	return nil
}

type stubCounterRepo struct {
	counters map[uuid.UUID]domain.Counter
}

func newStubCounterRepo(list ...domain.Counter) *stubCounterRepo {
	m := make(map[uuid.UUID]domain.Counter, len(list))
	for _, c := range list {
		m[c.ID] = c
	}
	return &stubCounterRepo{counters: m}
}

func (r *stubCounterRepo) ListByBranch(_ context.Context, branchID uuid.UUID) ([]domain.Counter, error) {
	var out []domain.Counter
	for _, c := range r.counters {
		if c.BranchID == branchID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *stubCounterRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Counter, error) {
	c, ok := r.counters[id]
	if !ok {
		return nil, domain.ErrNotFound("counter not found")
	}
	cp := c
	return &cp, nil
}

func (r *stubCounterRepo) Create(_ context.Context, counter *domain.Counter, serviceIDs []uuid.UUID) error {
	counter.ServiceIDs = serviceIDs
	r.counters[counter.ID] = *counter
	return nil
}

func (r *stubCounterRepo) Update(_ context.Context, counter *domain.Counter, serviceIDs []uuid.UUID, replaceServices bool) error {
	if replaceServices {
		counter.ServiceIDs = serviceIDs
	}
	r.counters[counter.ID] = *counter
	return nil
}

func TestServiceCatalogService_ValidationAndIsolation(t *testing.T) {
	branchA := domain.Branch{ID: uuid.New(), Code: "RS-A", Name: "RS A", Timezone: "Asia/Jakarta", MaxRecall: 3, RequeueGraceMinutes: 60, IsActive: true}
	branchB := domain.Branch{ID: uuid.New(), Code: "RS-B", Name: "RS B", Timezone: "Asia/Jakarta", MaxRecall: 3, RequeueGraceMinutes: 60, IsActive: true}
	existingSvc := domain.Service{
		ID:                 uuid.New(),
		BranchID:           branchA.ID,
		Code:               "PENDAFTARAN",
		Name:               "Pendaftaran",
		Prefix:             "A",
		AvgServiceSeconds:  180,
		PriorityRatioLimit: 2,
		OpenTime:           "07:00:00",
		CloseTime:          "17:00:00",
		IsActive:           true,
	}

	bRepo := newStubBranchRepo(branchA, branchB)
	sRepo := newStubServiceRepo(existingSvc)
	svc := NewServiceCatalogService(bRepo, sRepo)

	adminA := &domain.Actor{Role: domain.RoleBranchAdmin, BranchID: &branchA.ID}
	adminB := &domain.Actor{Role: domain.RoleBranchAdmin, BranchID: &branchB.ID}

	tests := []struct {
		name     string
		actor    *domain.Actor
		branchID uuid.UUID
		in       CreateServiceInput
		wantCode string
	}{
		{
			name:     "valid service creation",
			actor:    adminA,
			branchID: branchA.ID,
			in:       CreateServiceInput{Code: "poli_umum", Name: "Poli Umum", Prefix: "b", OpenTime: "08:00", CloseTime: "16:00"},
		},
		{
			name:     "reject invalid time format",
			actor:    adminA,
			branchID: branchA.ID,
			in:       CreateServiceInput{Code: "POLI_GIGI", Name: "Poli Gigi", Prefix: "C", OpenTime: "25:00", CloseTime: "08:00"},
			wantCode: domain.ErrCodeValidation,
		},
		{
			name:     "reject duplicate prefix in same branch",
			actor:    adminA,
			branchID: branchA.ID,
			in:       CreateServiceInput{Code: "OTHER", Name: "Other", Prefix: "A", OpenTime: "07:00", CloseTime: "17:00"},
			wantCode: domain.ErrCodeConflict,
		},
		{
			name:     "reject cross-branch service creation",
			actor:    adminB,
			branchID: branchA.ID,
			in:       CreateServiceInput{Code: "FARMASI", Name: "Farmasi", Prefix: "F", OpenTime: "07:00", CloseTime: "17:00"},
			wantCode: domain.ErrCodeForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			created, err := svc.Create(context.Background(), tc.actor, tc.branchID, tc.in)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("expected nil error, got %v", err)
				}
				if created.Prefix != "B" || created.Code != "POLI_UMUM" {
					t.Fatalf("expected uppercase normalization, got code=%s prefix=%s", created.Code, created.Prefix)
				}
				return
			}
			var appErr *domain.AppError
			if !errors.As(err, &appErr) || appErr.Code != tc.wantCode {
				t.Fatalf("expected %s, got %v", tc.wantCode, err)
			}
		})
	}

	t.Run("allow 24h and overnight hours", func(t *testing.T) {
		if _, err := svc.Create(context.Background(), adminA, branchA.ID, CreateServiceInput{
			Code: "IGD_24H", Name: "IGD 24 Jam", Prefix: "G", OpenTime: "08:00", CloseTime: "08:00",
		}); err != nil {
			t.Fatalf("expected 24h hours to succeed, got %v", err)
		}
		if _, err := svc.Create(context.Background(), adminA, branchA.ID, CreateServiceInput{
			Code: "NIGHT_SHIFT", Name: "Shift Malam", Prefix: "N", OpenTime: "22:00", CloseTime: "06:00",
		}); err != nil {
			t.Fatalf("expected overnight hours to succeed, got %v", err)
		}
	})
}

func TestBranchService_InvalidTimezone(t *testing.T) {
	bRepo := newStubBranchRepo()
	svc := NewBranchService(bRepo)
	super := &domain.Actor{Role: domain.RoleSuperAdmin}

	_, err := svc.Create(context.Background(), super, CreateBranchInput{
		Code:     "RS-X",
		Name:     "RS X",
		Timezone: "Mars/Olympus",
	})
	var appErr *domain.AppError
	if !errors.As(err, &appErr) || appErr.Code != domain.ErrCodeValidation {
		t.Fatalf("expected validation error for invalid timezone, got %v", err)
	}
}

func TestCounterService_MultiServiceAndStaffStatus(t *testing.T) {
	branchA := domain.Branch{ID: uuid.New(), Code: "RS-A", Name: "RS A", Timezone: "Asia/Jakarta", MaxRecall: 3, RequeueGraceMinutes: 60, IsActive: true}
	branchB := domain.Branch{ID: uuid.New(), Code: "RS-B", Name: "RS B", Timezone: "Asia/Jakarta", MaxRecall: 3, RequeueGraceMinutes: 60, IsActive: true}

	svcA1 := domain.Service{ID: uuid.New(), BranchID: branchA.ID, Code: "POLI_UMUM", Prefix: "B"}
	svcA2 := domain.Service{ID: uuid.New(), BranchID: branchA.ID, Code: "POLI_GIGI", Prefix: "C"}
	svcB1 := domain.Service{ID: uuid.New(), BranchID: branchB.ID, Code: "FARMASI", Prefix: "F"}

	staffID := uuid.New()
	staffUser := domain.User{ID: staffID, BranchID: &branchA.ID, Username: "staff_a", Role: domain.RoleCounterStaff, IsActive: true}

	bRepo := newStubBranchRepo(branchA, branchB)
	sRepo := newStubServiceRepo(svcA1, svcA2, svcB1)
	cRepo := newStubCounterRepo()
	uRepo := newStubUserRepo(staffUser)
	counterSvc := NewCounterService(bRepo, cRepo, sRepo, uRepo)

	adminA := &domain.Actor{Role: domain.RoleBranchAdmin, BranchID: &branchA.ID}
	staffActor := &domain.Actor{UserID: &staffID, Role: domain.RoleCounterStaff, BranchID: &branchA.ID}

	// Reject service from another branch
	if _, err := counterSvc.Create(context.Background(), adminA, branchA.ID, CreateCounterInput{
		Code:       "C1",
		Name:       "Loket 1",
		ServiceIDs: []uuid.UUID{svcA1.ID, svcB1.ID},
	}); err == nil {
		t.Fatalf("expected validation error when assigning service from another branch")
	}

	// Create counter with 2 services in same branch
	created, err := counterSvc.Create(context.Background(), adminA, branchA.ID, CreateCounterInput{
		Code:           "c1",
		Name:           "Loket 1",
		AssignedUserID: &staffID,
		ServiceIDs:     []uuid.UUID{svcA1.ID, svcA2.ID, svcA1.ID},
	})
	if err != nil {
		t.Fatalf("create counter failed: %v", err)
	}
	if len(created.ServiceIDs) != 2 {
		t.Fatalf("expected deduplicated 2 service_ids, got %d", len(created.ServiceIDs))
	}

	// Staff can toggle status to OPEN
	openStatus := domain.CounterStatusOpen
	updated, err := counterSvc.Update(context.Background(), staffActor, created.ID, UpdateCounterInput{Status: &openStatus})
	if err != nil {
		t.Fatalf("staff status toggle failed: %v", err)
	}
	if updated.Status != domain.CounterStatusOpen {
		t.Fatalf("expected OPEN, got %s", updated.Status)
	}

	// Staff cannot rename counter
	newName := "Hacked"
	if _, err := counterSvc.Update(context.Background(), staffActor, created.ID, UpdateCounterInput{Name: &newName}); err == nil {
		t.Fatalf("expected forbidden error when staff tries to rename counter")
	}

	// Admin can unassign staff from counter (set assigned_user_id to nil)
	unassigned, err := counterSvc.Update(context.Background(), adminA, created.ID, UpdateCounterInput{
		HasAssignedUserID: true,
		AssignedUserID:    nil,
	})
	if err != nil {
		t.Fatalf("admin unassign counter failed: %v", err)
	}
	if unassigned.AssignedUserID != nil {
		t.Fatalf("expected assigned_user_id to be nil, got %v", unassigned.AssignedUserID)
	}
}
