package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
)

type counterModel struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey"`
	BranchID        uuid.UUID  `gorm:"type:uuid;column:branch_id"`
	Code            string     `gorm:"column:code"`
	Name            string     `gorm:"column:name"`
	Status          string     `gorm:"column:status"`
	AssignedUserID  *uuid.UUID `gorm:"type:uuid;column:assigned_user_id"`
	CurrentTicketID *uuid.UUID `gorm:"type:uuid;column:current_ticket_id"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (counterModel) TableName() string { return "counters" }

type counterServiceModel struct {
	CounterID      uuid.UUID `gorm:"type:uuid;primaryKey;column:counter_id"`
	ServiceID      uuid.UUID `gorm:"type:uuid;primaryKey;column:service_id"`
	PriorityWeight int       `gorm:"column:priority_weight"`
}

func (counterServiceModel) TableName() string { return "counter_services" }

func (m counterModel) toDomain(serviceIDs []uuid.UUID) domain.Counter {
	if serviceIDs == nil {
		serviceIDs = []uuid.UUID{}
	}
	return domain.Counter{
		ID:              m.ID,
		BranchID:        m.BranchID,
		Code:            m.Code,
		Name:            m.Name,
		Status:          domain.CounterStatus(m.Status),
		AssignedUserID:  m.AssignedUserID,
		CurrentTicketID: m.CurrentTicketID,
		ServiceIDs:      serviceIDs,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

// CounterRepo implements domain.CounterRepository using GORM and PostgreSQL.
type CounterRepo struct {
	db *gorm.DB
}

func NewCounterRepo(db *gorm.DB) *CounterRepo {
	return &CounterRepo{db: db}
}

func (r *CounterRepo) ListByBranch(ctx context.Context, branchID uuid.UUID) ([]domain.Counter, error) {
	var rows []counterModel
	if err := r.db.WithContext(ctx).
		Where("branch_id = ?", branchID).
		Order("code ASC, created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return []domain.Counter{}, nil
	}

	counterIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		counterIDs = append(counterIDs, row.ID)
	}

	var mappings []counterServiceModel
	if err := r.db.WithContext(ctx).
		Where("counter_id IN ?", counterIDs).
		Find(&mappings).Error; err != nil {
		return nil, err
	}

	svcMap := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, m := range mappings {
		svcMap[m.CounterID] = append(svcMap[m.CounterID], m.ServiceID)
	}

	out := make([]domain.Counter, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain(svcMap[row.ID]))
	}
	return out, nil
}

func (r *CounterRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Counter, error) {
	var row counterModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("counter not found")
	}
	if err != nil {
		return nil, err
	}

	var mappings []counterServiceModel
	if err := r.db.WithContext(ctx).Where("counter_id = ?", id).Find(&mappings).Error; err != nil {
		return nil, err
	}
	serviceIDs := make([]uuid.UUID, 0, len(mappings))
	for _, m := range mappings {
		serviceIDs = append(serviceIDs, m.ServiceID)
	}

	c := row.toDomain(serviceIDs)
	return &c, nil
}

func (r *CounterRepo) Create(ctx context.Context, counter *domain.Counter, serviceIDs []uuid.UUID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		model := counterModel{
			ID:              counter.ID,
			BranchID:        counter.BranchID,
			Code:            counter.Code,
			Name:            counter.Name,
			Status:          string(counter.Status),
			AssignedUserID:  counter.AssignedUserID,
			CurrentTicketID: counter.CurrentTicketID,
			CreatedAt:       counter.CreatedAt,
			UpdatedAt:       counter.UpdatedAt,
		}
		if err := tx.Create(&model).Error; err != nil {
			if isUniqueViolation(err) {
				return domain.ErrConflict("counter code already exists in branch", map[string]any{"code": counter.Code})
			}
			return err
		}

		if len(serviceIDs) > 0 {
			mappings := make([]counterServiceModel, 0, len(serviceIDs))
			for _, svcID := range serviceIDs {
				mappings = append(mappings, counterServiceModel{
					CounterID:      model.ID,
					ServiceID:      svcID,
					PriorityWeight: 1,
				})
			}
			if err := tx.Create(&mappings).Error; err != nil {
				return err
			}
		}

		*counter = model.toDomain(serviceIDs)
		return nil
	})
	return err
}

func (r *CounterRepo) Update(ctx context.Context, counter *domain.Counter, serviceIDs []uuid.UUID, replaceServices bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&counterModel{}).Where("id = ?", counter.ID).Updates(map[string]any{
			"code":             counter.Code,
			"name":             counter.Name,
			"status":           string(counter.Status),
			"assigned_user_id": counter.AssignedUserID,
			"updated_at":       counter.UpdatedAt,
		}).Error
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrConflict("counter code already exists in branch", map[string]any{"code": counter.Code})
			}
			return err
		}

		if replaceServices {
			if err := tx.Where("counter_id = ?", counter.ID).Delete(&counterServiceModel{}).Error; err != nil {
				return err
			}
			if len(serviceIDs) > 0 {
				mappings := make([]counterServiceModel, 0, len(serviceIDs))
				for _, svcID := range serviceIDs {
					mappings = append(mappings, counterServiceModel{
						CounterID:      counter.ID,
						ServiceID:      svcID,
						PriorityWeight: 1,
					})
				}
				if err := tx.Create(&mappings).Error; err != nil {
					return err
				}
			}
			counter.ServiceIDs = serviceIDs
		}

		return nil
	})
}
