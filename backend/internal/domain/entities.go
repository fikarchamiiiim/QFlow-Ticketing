package domain

import (
	"time"

	"github.com/google/uuid"
)

// Branch represents a physical hospital, clinic, or public service location.
type Branch struct {
	ID                    uuid.UUID `json:"id"`
	Code                  string    `json:"code"`
	Name                  string    `json:"name"`
	Address               string    `json:"address"`
	Timezone              string    `json:"timezone"`
	MaxRecall             int       `json:"max_recall"`
	RecallCooldownSeconds int       `json:"recall_cooldown_seconds"`
	RequeueGraceMinutes   int       `json:"requeue_grace_minutes"`
	IsActive              bool      `json:"is_active"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// Service represents a queueable service or clinic department within a branch.
type Service struct {
	ID                 uuid.UUID `json:"id"`
	BranchID           uuid.UUID `json:"branch_id"`
	Code               string    `json:"code"`
	Name               string    `json:"name"`
	Prefix             string    `json:"prefix"`
	AvgServiceSeconds  int       `json:"avg_service_seconds"`
	PriorityRatioLimit int       `json:"priority_ratio_limit"`
	OpenTime           string    `json:"open_time"`
	CloseTime          string    `json:"close_time"`
	IsActive           bool      `json:"is_active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Counter represents a physical desk or examination room serving one or more services.
type Counter struct {
	ID              uuid.UUID     `json:"id"`
	BranchID        uuid.UUID     `json:"branch_id"`
	Code            string        `json:"code"`
	Name            string        `json:"name"`
	Status          CounterStatus `json:"status"`
	AssignedUserID  *uuid.UUID    `json:"assigned_user_id,omitempty"`
	CurrentTicketID *uuid.UUID    `json:"current_ticket_id,omitempty"`
	ServiceIDs      []uuid.UUID   `json:"service_ids"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// CounterServiceMapping links a counter to a service with an optional priority weight.
type CounterServiceMapping struct {
	CounterID      uuid.UUID
	ServiceID      uuid.UUID
	PriorityWeight int
}

// User represents an authenticated staff or admin account.
type User struct {
	ID           uuid.UUID  `json:"id"`
	BranchID     *uuid.UUID `json:"branch_id,omitempty"`
	Username     string     `json:"username"`
	FullName     string     `json:"full_name"`
	PasswordHash string     `json:"-"`
	Role         Role       `json:"role"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// IoTDevice represents a registered hardware node or authenticated web kiosk/display client.
type IoTDevice struct {
	ID              uuid.UUID      `json:"id"`
	BranchID        uuid.UUID      `json:"branch_id"`
	DeviceUID       string         `json:"device_uid"`
	DeviceType      DeviceType     `json:"device_type"`
	CounterID       *uuid.UUID     `json:"counter_id,omitempty"`
	AuthSecretHash  string         `json:"-"`
	Status          DeviceStatus   `json:"status"`
	FirmwareVersion *string        `json:"firmware_version,omitempty"`
	LastSeenAt      *time.Time     `json:"last_seen_at,omitempty"`
	Telemetry       map[string]any `json:"telemetry,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// Actor holds the authenticated caller identity passed from transport middleware to services.
type Actor struct {
	UserID   *uuid.UUID
	DeviceID *uuid.UUID
	BranchID *uuid.UUID
	Role     Role
	Username string
	IsDevice bool
}

// TicketSequence tracks daily ticket numbering and priority streak per service.
type TicketSequence struct {
	BranchID       uuid.UUID `json:"branch_id"`
	ServiceID      uuid.UUID `json:"service_id"`
	QueueDate      time.Time `json:"queue_date"`
	LastNumber     int       `json:"last_number"`
	PriorityStreak int       `json:"priority_streak"`
}

// TicketJourney represents a single visitor session across one or more services.
type TicketJourney struct {
	ID            uuid.UUID     `json:"id"`
	BranchID      uuid.UUID     `json:"branch_id"`
	TrackingToken string        `json:"tracking_token"`
	VisitorLabel  *string       `json:"visitor_label,omitempty"`
	Status        JourneyStatus `json:"status"`
	StartedAt     time.Time     `json:"started_at"`
	CompletedAt   *time.Time    `json:"completed_at,omitempty"`
}

// Ticket represents an individual queue ticket within a journey and service.
type Ticket struct {
	ID                      uuid.UUID      `json:"id"`
	BranchID                uuid.UUID      `json:"branch_id"`
	JourneyID               uuid.UUID      `json:"journey_id"`
	ServiceID               uuid.UUID      `json:"service_id"`
	CounterID               *uuid.UUID     `json:"counter_id,omitempty"`
	TransferredFromTicketID *uuid.UUID     `json:"transferred_from_ticket_id,omitempty"`
	QueueDate               time.Time      `json:"queue_date"`
	SequenceNumber          int            `json:"sequence_number"`
	TicketNumber            string         `json:"ticket_number"`
	Priority                TicketPriority `json:"priority"`
	Status                  TicketStatus   `json:"status"`
	RecallCount             int            `json:"recall_count"`
	HoldReason              *string        `json:"hold_reason,omitempty"`
	LastCalledAt            *time.Time     `json:"last_called_at,omitempty"`
	CalledAt                *time.Time     `json:"called_at,omitempty"`
	ServingStartedAt        *time.Time     `json:"serving_started_at,omitempty"`
	HeldAt                  *time.Time     `json:"held_at,omitempty"`
	ResumedAt               *time.Time     `json:"resumed_at,omitempty"`
	SkippedAt               *time.Time     `json:"skipped_at,omitempty"`
	RequeuedAt              *time.Time     `json:"requeued_at,omitempty"`
	CompletedAt             *time.Time     `json:"completed_at,omitempty"`
	ServiceDurationSeconds  *int           `json:"service_duration_seconds,omitempty"`
	CreatedAt               time.Time      `json:"created_at"`
	UpdatedAt               time.Time      `json:"updated_at"`
}

// TicketEvent represents an immutable audit log entry for ticket lifecycle changes.
type TicketEvent struct {
	ID         int64          `json:"id"`
	TicketID   uuid.UUID      `json:"ticket_id"`
	BranchID   uuid.UUID      `json:"branch_id"`
	EventType  string         `json:"event_type"`
	FromStatus *TicketStatus  `json:"from_status,omitempty"`
	ToStatus   TicketStatus   `json:"to_status"`
	ActorType  ActorType      `json:"actor_type"`
	ActorID    string         `json:"actor_id"`
	CounterID  *uuid.UUID     `json:"counter_id,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

// ServicePriorityCandidate specifies a (service_id, priority) pair for SKIP LOCKED selection.
type ServicePriorityCandidate struct {
	ServiceID uuid.UUID
	Priority  TicketPriority
}

// ETABaseMetrics holds aggregated metrics used to compute waiting time estimates.
type ETABaseMetrics struct {
	AvgDurationSeconds int `json:"avg_duration_seconds"`
	CompletedCount     int `json:"completed_count"`
	ActiveCounters     int `json:"active_counters"`
}

// KioskServiceMenuItem summarizes a service on the Kiosk menu with live wait info.
type KioskServiceMenuItem struct {
	Service
	IsOpenNow    bool `json:"is_open_now"`
	WaitingCount int  `json:"waiting_count"`
	ETASeconds   int  `json:"eta_seconds"`
	ETAMinutes   int  `json:"eta_minutes"`
}

// KioskMenuResult represents the full Kiosk menu response for a branch.
type KioskMenuResult struct {
	Branch   Branch                 `json:"branch"`
	Services []KioskServiceMenuItem `json:"services"`
}

// IssuedTicketResult holds the newly issued ticket, journey token, and initial ETA.
type IssuedTicketResult struct {
	Ticket        Ticket         `json:"ticket"`
	Journey       JourneySummary `json:"journey"`
	Service       Service        `json:"service"`
	QueuePosition int            `json:"queue_position"`
	ETASeconds    int            `json:"eta_seconds"`
	ETAMinutes    int            `json:"eta_minutes"`
}

// JourneySummary contains public tracking info returned when a ticket is issued.
type JourneySummary struct {
	ID            uuid.UUID     `json:"id"`
	TrackingToken string        `json:"tracking_token"`
	Status        JourneyStatus `json:"status"`
	TrackURL      string        `json:"track_url"`
}

// TransferTicketResult holds both the transferred previous ticket and the newly created ticket.
type TransferTicketResult struct {
	OldTicket     Ticket  `json:"old_ticket"`
	NewTicket     Ticket  `json:"new_ticket"`
	TargetService Service `json:"target_service"`
	TrackingToken string  `json:"tracking_token"`
	QueuePosition int     `json:"queue_position"`
	ETASeconds    int     `json:"eta_seconds"`
	ETAMinutes    int     `json:"eta_minutes"`
}

// JourneyStage represents one step in a visitor's multi-stage journey timeline.
type JourneyStage struct {
	Ticket      Ticket  `json:"ticket"`
	ServiceName string  `json:"service_name"`
	ServiceCode string  `json:"service_code"`
	CounterCode *string `json:"counter_code,omitempty"`
	CounterName *string `json:"counter_name,omitempty"`
}

// JourneyTrackResult is returned by the public QR tracker endpoint.
type JourneyTrackResult struct {
	Journey       TicketJourney  `json:"journey"`
	Branch        Branch         `json:"branch"`
	ActiveStage   *JourneyStage  `json:"active_stage,omitempty"`
	QueuePosition int            `json:"queue_position"`
	ETASeconds    int            `json:"eta_seconds"`
	ETAMinutes    int            `json:"eta_minutes"`
	Stages        []JourneyStage `json:"stages"`
}
