package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type iotDeviceModel struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey"`
	BranchID        uuid.UUID  `gorm:"type:uuid;column:branch_id"`
	DeviceUID       string     `gorm:"column:device_uid"`
	DeviceType      string     `gorm:"column:device_type"`
	CounterID       *uuid.UUID `gorm:"type:uuid;column:counter_id"`
	AuthSecretHash  string     `gorm:"column:auth_secret_hash"`
	Status          string     `gorm:"column:status"`
	FirmwareVersion *string    `gorm:"column:firmware_version"`
	LastSeenAt      *time.Time `gorm:"column:last_seen_at"`
	Telemetry       string     `gorm:"type:jsonb;column:telemetry"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (iotDeviceModel) TableName() string { return "iot_devices" }

func (m iotDeviceModel) toDomain() domain.IoTDevice {
	var telemetry map[string]any
	if m.Telemetry != "" {
		_ = json.Unmarshal([]byte(m.Telemetry), &telemetry)
	}
	return domain.IoTDevice{
		ID:              m.ID,
		BranchID:        m.BranchID,
		DeviceUID:       m.DeviceUID,
		DeviceType:      domain.DeviceType(m.DeviceType),
		CounterID:       m.CounterID,
		AuthSecretHash:  m.AuthSecretHash,
		Status:          domain.DeviceStatus(m.Status),
		FirmwareVersion: m.FirmwareVersion,
		LastSeenAt:      m.LastSeenAt,
		Telemetry:       telemetry,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

// DeviceRepo implements domain.DeviceRepository using GORM and PostgreSQL.
type DeviceRepo struct {
	db *gorm.DB
}

func NewDeviceRepo(db *gorm.DB) *DeviceRepo {
	return &DeviceRepo{db: db}
}

func (r *DeviceRepo) ListByBranch(ctx context.Context, branchID uuid.UUID) ([]domain.IoTDevice, error) {
	var rows []iotDeviceModel
	if err := r.db.WithContext(ctx).
		Where("branch_id = ?", branchID).
		Order("device_uid ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.IoTDevice, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *DeviceRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.IoTDevice, error) {
	var row iotDeviceModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("device not found")
	}
	if err != nil {
		return nil, err
	}
	d := row.toDomain()
	return &d, nil
}

func (r *DeviceRepo) FindByUID(ctx context.Context, deviceUID string) (*domain.IoTDevice, error) {
	var row iotDeviceModel
	err := r.db.WithContext(ctx).Where("device_uid = ?", deviceUID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("device not found")
	}
	if err != nil {
		return nil, err
	}
	d := row.toDomain()
	return &d, nil
}

func (r *DeviceRepo) Create(ctx context.Context, device *domain.IoTDevice) error {
	telemetryBytes := []byte("{}")
	if len(device.Telemetry) > 0 {
		if b, err := json.Marshal(device.Telemetry); err == nil {
			telemetryBytes = b
		}
	}
	model := iotDeviceModel{
		ID:              device.ID,
		BranchID:        device.BranchID,
		DeviceUID:       device.DeviceUID,
		DeviceType:      string(device.DeviceType),
		CounterID:       device.CounterID,
		AuthSecretHash:  device.AuthSecretHash,
		Status:          string(device.Status),
		FirmwareVersion: device.FirmwareVersion,
		LastSeenAt:      device.LastSeenAt,
		Telemetry:       string(telemetryBytes),
		CreatedAt:       device.CreatedAt,
		UpdatedAt:       device.UpdatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&model).Error; err != nil {
		if isUniqueViolation(err) {
			return domain.ErrConflict("device_uid already exists", map[string]any{"device_uid": device.DeviceUID})
		}
		return err
	}
	*device = model.toDomain()
	return nil
}

func (r *DeviceRepo) UpdateSecretHash(ctx context.Context, id uuid.UUID, hash string, updatedAt time.Time) error {
	return r.db.WithContext(ctx).
		Model(&iotDeviceModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"auth_secret_hash": hash,
			"updated_at":       updatedAt,
		}).Error
}

func (r *DeviceRepo) UpdatePresence(
	ctx context.Context,
	deviceUID string,
	status domain.DeviceStatus,
	lastSeenAt time.Time,
	firmwareVersion *string,
	telemetry map[string]any,
) error {
	updates := map[string]any{
		"status":       string(status),
		"last_seen_at": lastSeenAt,
		"updated_at":   lastSeenAt,
	}
	if firmwareVersion != nil && *firmwareVersion != "" {
		updates["firmware_version"] = *firmwareVersion
	}
	if len(telemetry) > 0 {
		if b, err := json.Marshal(telemetry); err == nil {
			updates["telemetry"] = string(b)
		}
	}
	return r.db.WithContext(ctx).
		Model(&iotDeviceModel{}).
		Where("device_uid = ?", deviceUID).
		Updates(updates).Error
}

func (r *DeviceRepo) UpsertByUID(ctx context.Context, device *domain.IoTDevice) error {
	model := iotDeviceModel{
		ID:              device.ID,
		BranchID:        device.BranchID,
		DeviceUID:       device.DeviceUID,
		DeviceType:      string(device.DeviceType),
		CounterID:       device.CounterID,
		AuthSecretHash:  device.AuthSecretHash,
		Status:          string(device.Status),
		FirmwareVersion: device.FirmwareVersion,
		LastSeenAt:      device.LastSeenAt,
		Telemetry:       "{}",
		CreatedAt:       device.CreatedAt,
		UpdatedAt:       device.UpdatedAt,
	}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "device_uid"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"branch_id",
			"device_type",
			"counter_id",
			"auth_secret_hash",
			"updated_at",
		}),
	}).Create(&model).Error
	if err != nil {
		return err
	}
	*device = model.toDomain()
	return nil
}
