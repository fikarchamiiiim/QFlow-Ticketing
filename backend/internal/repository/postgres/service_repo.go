package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
)

type serviceModel struct {
	ID                 uuid.UUID `gorm:"type:uuid;primaryKey"`
	BranchID           uuid.UUID `gorm:"type:uuid;column:branch_id"`
	Code               string    `gorm:"column:code"`
	Name               string    `gorm:"column:name"`
	Prefix             string    `gorm:"column:prefix"`
	AvgServiceSeconds  int       `gorm:"column:avg_service_seconds"`
	PriorityRatioLimit int       `gorm:"column:priority_ratio_limit"`
	OpenTime           string    `gorm:"column:open_time"`
	CloseTime          string    `gorm:"column:close_time"`
	IsActive           bool      `gorm:"column:is_active"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
}

func (serviceModel) TableName() string { return "services" }

func (m serviceModel) toDomain() domain.Service {
	return domain.Service(m)
}

func serviceFromDomain(s *domain.Service) serviceModel {
	return serviceModel(*s)
}

// ServiceRepo implements domain.ServiceRepository using GORM and PostgreSQL.
type ServiceRepo struct {
	db *gorm.DB
}

func NewServiceRepo(db *gorm.DB) *ServiceRepo {
	return &ServiceRepo{db: db}
}

func (r *ServiceRepo) ListByBranch(ctx context.Context, branchID uuid.UUID) ([]domain.Service, error) {
	var rows []serviceModel
	if err := r.db.WithContext(ctx).
		Where("branch_id = ?", branchID).
		Order("prefix ASC, created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Service, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *ServiceRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Service, error) {
	var row serviceModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("service not found")
	}
	if err != nil {
		return nil, err
	}
	s := row.toDomain()
	return &s, nil
}

func (r *ServiceRepo) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Service, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []serviceModel
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Service, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *ServiceRepo) ExistsCodeOrPrefix(ctx context.Context, branchID uuid.UUID, code, prefix string, excludeID *uuid.UUID) (bool, error) {
	q := r.db.WithContext(ctx).Model(&serviceModel{}).
		Where("branch_id = ? AND (code = ? OR prefix = ?)", branchID, code, prefix)
	if excludeID != nil {
		q = q.Where("id <> ?", *excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *ServiceRepo) Create(ctx context.Context, service *domain.Service) error {
	model := serviceFromDomain(service)
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("service code or prefix already exists in branch", map[string]any{
				"code":   service.Code,
				"prefix": service.Prefix,
			})
		}
		return err
	}
	*service = model.toDomain()
	return nil
}

func (r *ServiceRepo) Update(ctx context.Context, service *domain.Service) error {
	model := serviceFromDomain(service)
	err := r.db.WithContext(ctx).Model(&serviceModel{}).Where("id = ?", service.ID).Updates(map[string]any{
		"code":                 model.Code,
		"name":                 model.Name,
		"prefix":               model.Prefix,
		"avg_service_seconds":  model.AvgServiceSeconds,
		"priority_ratio_limit": model.PriorityRatioLimit,
		"open_time":            model.OpenTime,
		"close_time":           model.CloseTime,
		"is_active":            model.IsActive,
		"updated_at":           model.UpdatedAt,
	}).Error
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("service code or prefix already exists in branch", map[string]any{
				"code":   service.Code,
				"prefix": service.Prefix,
			})
		}
		return err
	}
	return nil
}
