package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
)

type userModel struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey"`
	BranchID     *uuid.UUID `gorm:"type:uuid;column:branch_id"`
	Username     string     `gorm:"column:username"`
	FullName     string     `gorm:"column:full_name"`
	PasswordHash string     `gorm:"column:password_hash"`
	Role         string     `gorm:"column:role"`
	IsActive     bool       `gorm:"column:is_active"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

func (userModel) TableName() string { return "users" }

func (m userModel) toDomain() domain.User {
	return domain.User{
		ID:           m.ID,
		BranchID:     m.BranchID,
		Username:     m.Username,
		FullName:     m.FullName,
		PasswordHash: m.PasswordHash,
		Role:         domain.Role(m.Role),
		IsActive:     m.IsActive,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}

// UserRepo implements domain.UserRepository using GORM and PostgreSQL.
type UserRepo struct {
	db *gorm.DB
}

func NewUserRepo(db *gorm.DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	var row userModel
	err := r.db.WithContext(ctx).Where("username = ?", username).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("user not found")
	}
	if err != nil {
		return nil, err
	}
	u := row.toDomain()
	return &u, nil
}

func (r *UserRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var row userModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("user not found")
	}
	if err != nil {
		return nil, err
	}
	u := row.toDomain()
	return &u, nil
}

func (r *UserRepo) List(ctx context.Context, branchID *uuid.UUID) ([]domain.User, error) {
	q := r.db.WithContext(ctx).Order("created_at ASC")
	if branchID != nil {
		q = q.Where("branch_id = ?", *branchID)
	}
	var rows []userModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *UserRepo) Create(ctx context.Context, user *domain.User) error {
	model := userModel{
		ID:           user.ID,
		BranchID:     user.BranchID,
		Username:     user.Username,
		FullName:     user.FullName,
		PasswordHash: user.PasswordHash,
		Role:         string(user.Role),
		IsActive:     user.IsActive,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("username already exists", map[string]any{"username": user.Username})
		}
		return err
	}
	*user = model.toDomain()
	return nil
}
