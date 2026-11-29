package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// RegisterDeviceInput contains fields to register a new IoT or web device.
type RegisterDeviceInput struct {
	DeviceUID       string
	DeviceType      domain.DeviceType
	CounterID       *uuid.UUID
	FirmwareVersion *string
}

// RegisterDeviceResult returns the created device and its one-time plaintext auth secret.
type RegisterDeviceResult struct {
	Device     domain.IoTDevice `json:"device"`
	AuthSecret string           `json:"auth_secret"`
}

// DeviceService manages IoT & web device registration, listing, and secret rotation.
type DeviceService struct {
	branches        domain.BranchRepository
	counters        domain.CounterRepository
	devices         domain.DeviceRepository
	onSecretRotated func(deviceUID string)
}

func NewDeviceService(
	branches domain.BranchRepository,
	counters domain.CounterRepository,
	devices domain.DeviceRepository,
) *DeviceService {
	return &DeviceService{
		branches: branches,
		counters: counters,
		devices:  devices,
	}
}

// SetAuthCacheInvalidator registers a callback invoked after a device secret is rotated.
func (s *DeviceService) SetAuthCacheInvalidator(fn func(deviceUID string)) {
	s.onSecretRotated = fn
}

func (s *DeviceService) ListByBranch(ctx context.Context, actor *domain.Actor, branchID uuid.UUID) ([]domain.IoTDevice, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}
	return s.devices.ListByBranch(ctx, branchID)
}

func (s *DeviceService) RegisterDevice(ctx context.Context, actor *domain.Actor, branchID uuid.UUID, in RegisterDeviceInput) (*RegisterDeviceResult, error) {
	if err := ensureBranchAccess(actor, branchID); err != nil {
		return nil, err
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can register devices")
	}
	if _, err := s.branches.FindByID(ctx, branchID); err != nil {
		return nil, err
	}

	uid := strings.TrimSpace(in.DeviceUID)
	if uid == "" || len(uid) > 64 {
		return nil, domain.ErrValidation("device_uid must be 1..64 characters", map[string]any{"field": "device_uid"})
	}
	if !isValidDeviceType(in.DeviceType) {
		return nil, domain.ErrValidation("invalid device_type", map[string]any{"field": "device_type"})
	}

	if in.CounterID != nil {
		counter, err := s.counters.FindByID(ctx, *in.CounterID)
		if err != nil {
			return nil, domain.ErrValidation("counter_id does not exist", map[string]any{"field": "counter_id"})
		}
		if counter.BranchID != branchID {
			return nil, domain.ErrValidation("counter_id belongs to another branch", map[string]any{"field": "counter_id"})
		}
	}

	secret, hash, err := generateDeviceSecret()
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	dev := &domain.IoTDevice{
		ID:              uuid.New(),
		BranchID:        branchID,
		DeviceUID:       uid,
		DeviceType:      in.DeviceType,
		CounterID:       in.CounterID,
		AuthSecretHash:  hash,
		Status:          domain.DeviceOffline,
		FirmwareVersion: in.FirmwareVersion,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.devices.Create(ctx, dev); err != nil {
		return nil, err
	}

	return &RegisterDeviceResult{
		Device:     *dev,
		AuthSecret: secret,
	}, nil
}

func (s *DeviceService) RotateSecret(ctx context.Context, actor *domain.Actor, deviceID uuid.UUID) (*RegisterDeviceResult, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can rotate device secrets")
	}

	dev, err := s.devices.FindByID(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	if err := ensureBranchAccess(actor, dev.BranchID); err != nil {
		return nil, err
	}

	secret, hash, err := generateDeviceSecret()
	if err != nil {
		return nil, err
	}

	if err := s.devices.UpdateSecretHash(ctx, dev.ID, hash, time.Now().UTC()); err != nil {
		return nil, err
	}
	if s.onSecretRotated != nil {
		s.onSecretRotated(dev.DeviceUID)
	}
	dev.AuthSecretHash = hash

	return &RegisterDeviceResult{
		Device:     *dev,
		AuthSecret: secret,
	}, nil
}

func generateDeviceSecret() (string, string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate device secret: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(buf)
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return "", "", fmt.Errorf("hash device secret: %w", err)
	}
	return secret, string(hash), nil
}

func isValidDeviceType(t domain.DeviceType) bool {
	switch t {
	case domain.DeviceCounterDisplay,
		domain.DeviceCounterButton,
		domain.DeviceKioskPrinter,
		domain.DeviceKioskButton,
		domain.DeviceKioskWeb,
		domain.DeviceDisplayWeb:
		return true
	default:
		return false
	}
}
