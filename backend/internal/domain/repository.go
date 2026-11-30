package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// BranchRepository defines persistence operations for branches.
type BranchRepository interface {
	List(ctx context.Context) ([]Branch, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Branch, error)
	FindByCode(ctx context.Context, code string) (*Branch, error)
	Create(ctx context.Context, branch *Branch) error
	Update(ctx context.Context, branch *Branch) error
}

// ServiceRepository defines persistence operations for branch services.
type ServiceRepository interface {
	ListByBranch(ctx context.Context, branchID uuid.UUID) ([]Service, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Service, error)
	FindByIDs(ctx context.Context, ids []uuid.UUID) ([]Service, error)
	ExistsCodeOrPrefix(ctx context.Context, branchID uuid.UUID, code, prefix string, excludeID *uuid.UUID) (bool, error)
	Create(ctx context.Context, service *Service) error
	Update(ctx context.Context, service *Service) error
}

// CounterRepository defines persistence operations for counters and their service mappings.
type CounterRepository interface {
	ListByBranch(ctx context.Context, branchID uuid.UUID) ([]Counter, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Counter, error)
	Create(ctx context.Context, counter *Counter, serviceIDs []uuid.UUID) error
	Update(ctx context.Context, counter *Counter, serviceIDs []uuid.UUID, replaceServices bool) error
}

// UserRepository defines persistence operations for system users.
type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*User, error)
	FindByID(ctx context.Context, id uuid.UUID) (*User, error)
	List(ctx context.Context, branchID *uuid.UUID) ([]User, error)
	Create(ctx context.Context, user *User) error
}

// DeviceRepository defines persistence operations for registered devices.
type DeviceRepository interface {
	ListByBranch(ctx context.Context, branchID uuid.UUID) ([]IoTDevice, error)
	FindByID(ctx context.Context, id uuid.UUID) (*IoTDevice, error)
	FindByUID(ctx context.Context, deviceUID string) (*IoTDevice, error)
	Create(ctx context.Context, device *IoTDevice) error
	UpdateSecretHash(ctx context.Context, id uuid.UUID, hash string, updatedAt time.Time) error
	UpdatePresence(ctx context.Context, deviceUID string, status DeviceStatus, lastSeenAt time.Time, firmwareVersion *string, telemetry map[string]any) error
	UpsertByUID(ctx context.Context, device *IoTDevice) error
}

// IoTDedupStore deduplicates MQTT button and command events within a short TTL window.
type IoTDedupStore interface {
	CheckAndMark(ctx context.Context, deviceUID, eventID string) (bool, error)
}

// RefreshTokenStore defines Redis operations for refresh token revocation & rotation.
type RefreshTokenStore interface {
	SaveRefreshToken(ctx context.Context, jti string, userID uuid.UUID, ttl time.Duration) error
	ConsumeRefreshTokenUserID(ctx context.Context, jti string) (uuid.UUID, error)
	RevokeRefreshToken(ctx context.Context, jti string) error
}

// QueueStore provides transactional and read operations for the queue engine.
type QueueStore interface {
	WithTx(ctx context.Context, fn func(tx QueueTx) error) error
	GetBranchByCode(ctx context.Context, code string) (*Branch, error)
	GetBranchByID(ctx context.Context, id uuid.UUID) (*Branch, error)
	ListServicesByBranch(ctx context.Context, branchID uuid.UUID) ([]Service, error)
	FindServiceByID(ctx context.Context, id uuid.UUID) (*Service, error)
	FindCounterByID(ctx context.Context, id uuid.UUID) (*Counter, error)
	ListCountersByBranch(ctx context.Context, branchID uuid.UUID) ([]Counter, error)
	ListTicketsByBranchAndDate(ctx context.Context, branchID uuid.UUID, queueDate time.Time) ([]Ticket, error)
	FindJourneyByToken(ctx context.Context, token string) (*TicketJourney, error)
	FindJourneyByID(ctx context.Context, id uuid.UUID) (*TicketJourney, error)
	ListTicketsByJourney(ctx context.Context, journeyID uuid.UUID) ([]Ticket, error)
	CountWaitingByService(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (int, error)
	CountWaitingByBranch(ctx context.Context, branchID uuid.UUID, queueDate time.Time) (map[uuid.UUID]int, error)
	CountWaitingAhead(ctx context.Context, ticket *Ticket) (int, error)
	GetETABaseMetrics(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (*ETABaseMetrics, error)
}

// WSTicketStore stores single-use short-lived WebSocket handshake tickets in Redis.
type WSTicketStore interface {
	Save(ctx context.Context, ticket string, payload WSTicketPayload, ttl time.Duration) error
	Consume(ctx context.Context, ticket string) (*WSTicketPayload, error)
}

// QueueTx defines atomic database operations executed within a single PostgreSQL transaction.
type QueueTx interface {
	GetBranchByID(ctx context.Context, id uuid.UUID) (*Branch, error)
	GetBranchByCode(ctx context.Context, code string) (*Branch, error)
	GetServiceByID(ctx context.Context, id uuid.UUID) (*Service, error)
	LockCounterForUpdate(ctx context.Context, counterID uuid.UUID) (*Counter, error)
	UpdateCounterCurrentTicket(ctx context.Context, counterID uuid.UUID, ticketID *uuid.UUID, updatedAt time.Time) error
	NextSequenceAtomic(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (int, error)
	LockSequencesForUpdate(ctx context.Context, branchID uuid.UUID, serviceIDs []uuid.UUID, queueDate time.Time) ([]TicketSequence, error)
	UpdatePriorityStreak(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time, streak int) error
	CreateJourney(ctx context.Context, journey *TicketJourney) error
	FindJourneyByID(ctx context.Context, id uuid.UUID) (*TicketJourney, error)
	UpdateJourneyStatus(ctx context.Context, journeyID uuid.UUID, status JourneyStatus, completedAt *time.Time) error
	CreateTicket(ctx context.Context, ticket *Ticket) error
	FindTicketByID(ctx context.Context, ticketID uuid.UUID) (*Ticket, error)
	LockTicketForUpdate(ctx context.Context, ticketID uuid.UUID) (*Ticket, error)
	UpdateTicket(ctx context.Context, ticket *Ticket) error
	ClaimNextWaitingTicket(ctx context.Context, branchID uuid.UUID, queueDate time.Time, candidates []ServicePriorityCandidate) (*Ticket, error)
	CountActiveTicketsInJourney(ctx context.Context, journeyID uuid.UUID) (int, error)
	CountWaitingAhead(ctx context.Context, ticket *Ticket) (int, error)
	InsertTicketEvent(ctx context.Context, event *TicketEvent) error
}

// ETACacheStore caches short-lived ETA base metrics per service in Redis.
type ETACacheStore interface {
	GetETAMetrics(ctx context.Context, branchID, serviceID uuid.UUID, dateKey string) (*ETABaseMetrics, error)
	SetETAMetrics(ctx context.Context, branchID, serviceID uuid.UUID, dateKey string, metrics *ETABaseMetrics, ttl time.Duration) error
}

// CachedHTTPResponse represents a serialized HTTP response cached for idempotency.
type CachedHTTPResponse struct {
	StatusCode int    `json:"status_code"`
	Body       string `json:"body"`
}

// IdempotencyStore stores short-lived HTTP idempotency locks and responses in Redis.
type IdempotencyStore interface {
	Get(ctx context.Context, key string) (*CachedHTTPResponse, error)
	AcquireLock(ctx context.Context, key, token string, ttl time.Duration) (bool, error)
	Save(ctx context.Context, key string, resp CachedHTTPResponse, ttl time.Duration) error
	ReleaseLock(ctx context.Context, key, token string) error
}

// AnalyticsRepository defines aggregated reporting and export queries per branch.
type AnalyticsRepository interface {
	GetSummary(ctx context.Context, branchID uuid.UUID, timezone string, fromDate, toDate time.Time) (*AnalyticsSummary, error)
	ListExportRows(ctx context.Context, branchID uuid.UUID, fromDate, toDate time.Time) ([]TicketExportRow, error)
}

// RateLimiterStore enforces fixed-window rate limits backed by Redis.
type RateLimiterStore interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfterSec int, err error)
}
