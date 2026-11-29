package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"strings"
	"sync"
	"time"

	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

const defaultDeviceAuthCacheTTL = 15 * time.Second

type cachedDeviceAuth struct {
	secretDigest [32]byte
	actor        domain.Actor
	expiresAt    time.Time
}

// DeviceAuthService authenticates web Kiosk and Display devices via X-Device-Token.
type DeviceAuthService struct {
	devices  domain.DeviceRepository
	cacheTTL time.Duration
	mu       sync.RWMutex
	cache    map[string]cachedDeviceAuth
}

func NewDeviceAuthService(devices domain.DeviceRepository) *DeviceAuthService {
	return &DeviceAuthService{
		devices:  devices,
		cacheTTL: defaultDeviceAuthCacheTTL,
		cache:    make(map[string]cachedDeviceAuth),
	}
}

// Invalidate removes cached verification state for a device UID (e.g., after secret rotation).
func (s *DeviceAuthService) Invalidate(deviceUID string) {
	s.mu.Lock()
	delete(s.cache, deviceUID)
	s.mu.Unlock()
}

// AuthenticateDeviceToken verifies tokens formatted as "<device_uid>:<secret>".
func (s *DeviceAuthService) AuthenticateDeviceToken(ctx context.Context, rawToken string) (*domain.Actor, error) {
	parts := strings.SplitN(strings.TrimSpace(rawToken), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, domain.ErrUnauthorized("invalid device token format")
	}

	deviceUID, secret := parts[0], parts[1]
	secretDigest := sha256.Sum256([]byte(secret))

	if s.cacheTTL > 0 {
		s.mu.RLock()
		entry, ok := s.cache[deviceUID]
		s.mu.RUnlock()
		if ok && time.Now().Before(entry.expiresAt) && subtle.ConstantTimeCompare(entry.secretDigest[:], secretDigest[:]) == 1 {
			return cloneDeviceActor(entry.actor), nil
		}
	}

	dev, err := s.devices.FindByUID(ctx, deviceUID)
	if err != nil {
		return nil, domain.ErrUnauthorized("unknown device")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(dev.AuthSecretHash), []byte(secret)); err != nil {
		return nil, domain.ErrUnauthorized("invalid device credentials")
	}

	var role domain.Role
	switch dev.DeviceType {
	case domain.DeviceKioskWeb, domain.DeviceKioskButton, domain.DeviceKioskPrinter:
		role = domain.RoleKioskDevice
	case domain.DeviceDisplayWeb:
		role = domain.RoleDisplayDevice
	default:
		role = domain.RoleIoTHardware
	}

	branchID := dev.BranchID
	deviceID := dev.ID
	actor := domain.Actor{
		DeviceID: &deviceID,
		BranchID: &branchID,
		Role:     role,
		Username: dev.DeviceUID,
		IsDevice: true,
	}

	if s.cacheTTL > 0 {
		s.mu.Lock()
		s.cache[deviceUID] = cachedDeviceAuth{
			secretDigest: secretDigest,
			actor:        actor,
			expiresAt:    time.Now().Add(s.cacheTTL),
		}
		s.mu.Unlock()
	}

	return cloneDeviceActor(actor), nil
}

func cloneDeviceActor(a domain.Actor) *domain.Actor {
	copied := a
	if a.BranchID != nil {
		b := *a.BranchID
		copied.BranchID = &b
	}
	if a.DeviceID != nil {
		d := *a.DeviceID
		copied.DeviceID = &d
	}
	return &copied
}
