package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
)

type branchModel struct {
	ID                    uuid.UUID `gorm:"type:uuid;primaryKey"`
	Code                  string    `gorm:"column:code"`
	Name                  string    `gorm:"column:name"`
	Address               string    `gorm:"column:address"`
	Timezone              string    `gorm:"column:timezone"`
	MaxRecall             int       `gorm:"column:max_recall"`
	RecallCooldownSeconds int       `gorm:"column:recall_cooldown_seconds"`
	RequeueGraceMinutes   int       `gorm:"column:requeue_grace_minutes"`
	IsActive              bool      `gorm:"column:is_active"`
	CreatedAt             time.Time `gorm:"column:created_at"`
	UpdatedAt             time.Time `gorm:"column:updated_at"`
}

func (branchModel) TableName() string { return "branches" }

func (m branchModel) toDomain() domain.Branch {
	return domain.Branch(m)
}

func branchFromDomain(b *domain.Branch) branchModel {
	return branchModel(*b)
}

// BranchRepo implements domain.BranchRepository using GORM and PostgreSQL.
type BranchRepo struct {
	db *gorm.DB
}

func NewBranchRepo(db *gorm.DB) *BranchRepo {
	return &BranchRepo{db: db}
}

func (r *BranchRepo) List(ctx context.Context) ([]domain.Branch, error) {
	var rows []branchModel
	if err := r.db.WithContext(ctx).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Branch, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *BranchRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Branch, error) {
	var row branchModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("branch not found")
	}
	if err != nil {
		return nil, err
	}
	b := row.toDomain()
	return &b, nil
}

func (r *BranchRepo) FindByCode(ctx context.Context, code string) (*domain.Branch, error) {
	var row branchModel
	err := r.db.WithContext(ctx).Where("code = ?", code).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("branch not found")
	}
	if err != nil {
		return nil, err
	}
	b := row.toDomain()
	return &b, nil
}

func (r *BranchRepo) Create(ctx context.Context, branch *domain.Branch) error {
	model := branchFromDomain(branch)
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("branch code already exists", map[string]any{"code": branch.Code})
		}
		return err
	}
	*branch = model.toDomain()
	return nil
}

func (r *BranchRepo) Update(ctx context.Context, branch *domain.Branch) error {
	model := branchFromDomain(branch)
	err := r.db.WithContext(ctx).Model(&branchModel{}).Where("id = ?", branch.ID).Updates(map[string]any{
		"code":                    model.Code,
		"name":                    model.Name,
		"address":                 model.Address,
		"timezone":                model.Timezone,
		"max_recall":              model.MaxRecall,
		"recall_cooldown_seconds": model.RecallCooldownSeconds,
		"requeue_grace_minutes":   model.RequeueGraceMinutes,
		"is_active":               model.IsActive,
		"updated_at":              model.UpdatedAt,
	}).Error
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("branch code already exists", map[string]any{"code": branch.Code})
		}
		return err
	}
	return nil
}
