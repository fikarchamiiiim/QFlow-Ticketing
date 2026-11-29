package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Standard WebSocket event types defined in the QFlow specification.
const (
	EventSnapshotSync         = "SNAPSHOT_SYNC"
	EventTicketCreated        = "TICKET_CREATED"
	EventTicketCalled         = "TICKET_CALLED"
	EventTicketRecalled       = "TICKET_RECALLED"
	EventTicketServing        = "TICKET_SERVING"
	EventTicketHeld           = "TICKET_HELD"
	EventTicketSkipped        = "TICKET_SKIPPED"
	EventTicketRequeued       = "TICKET_REQUEUED"
	EventTicketCompleted      = "TICKET_COMPLETED"
	EventTicketTransferred    = "TICKET_TRANSFERRED"
	EventTicketCancelled      = "TICKET_CANCELLED"
	EventCounterStatusChanged = "COUNTER_STATUS_CHANGED"
	EventIoTDeviceStatus      = "IOT_DEVICE_STATUS"
)

// EventEnvelope is the standard real-time WebSocket event envelope.
type EventEnvelope struct {
	EventID   string    `json:"event_id"`
	Type      string    `json:"type"`
	BranchID  string    `json:"branch_id"`
	Timestamp time.Time `json:"timestamp"`
	Version   int       `json:"version"`
	Payload   any       `json:"payload"`
}

// WSTicketPayload is stored in Redis for single-use WebSocket handshake tickets.
type WSTicketPayload struct {
	Room          string     `json:"room"`
	BranchID      *uuid.UUID `json:"branch_id,omitempty"`
	Role          Role       `json:"role"`
	TrackingToken string     `json:"tracking_token,omitempty"`
}

// CounterSnapshot represents a counter's current state in a display/staff snapshot.
type CounterSnapshot struct {
	Counter       Counter `json:"counter"`
	CurrentTicket *Ticket `json:"current_ticket,omitempty"`
	ServiceCode   string  `json:"service_code,omitempty"`
	ServiceName   string  `json:"service_name,omitempty"`
}

// ServiceWaitingSummary summarizes waiting counts and ETA per service.
type ServiceWaitingSummary struct {
	ServiceID    uuid.UUID `json:"service_id"`
	ServiceCode  string    `json:"service_code"`
	ServiceName  string    `json:"service_name"`
	Prefix       string    `json:"prefix"`
	WaitingCount int       `json:"waiting_count"`
	ETASeconds   int       `json:"eta_seconds"`
	ETAMinutes   int       `json:"eta_minutes"`
}

// RecentCallItem represents a recent call displayed in the waiting lobby board.
type RecentCallItem struct {
	TicketID     uuid.UUID      `json:"ticket_id"`
	TicketNumber string         `json:"ticket_number"`
	Priority     TicketPriority `json:"priority"`
	Status       TicketStatus   `json:"status"`
	CounterID    uuid.UUID      `json:"counter_id"`
	CounterCode  string         `json:"counter_code"`
	CounterName  string         `json:"counter_name"`
	ServiceName  string         `json:"service_name"`
	CalledAt     time.Time      `json:"called_at"`
}

// DisplaySnapshot is sent on initial WS connect/reconnect (SNAPSHOT_SYNC) and GET /display/:branchCode/snapshot.
type DisplaySnapshot struct {
	Branch                 Branch                  `json:"branch"`
	Counters               []CounterSnapshot       `json:"counters"`
	WaitingCountsByService []ServiceWaitingSummary `json:"waiting_counts_by_service"`
	RecentCalls            []RecentCallItem        `json:"recent_calls"`
	WaitingTickets         []Ticket                `json:"waiting_tickets,omitempty"`
	HeldTickets            []Ticket                `json:"held_tickets,omitempty"`
	SkippedTickets         []Ticket                `json:"skipped_tickets,omitempty"`
}

// CounterDisplayPayload is published to MQTT qflow/{branchCode}/counter/{counterCode}/display.
type CounterDisplayPayload struct {
	CounterCode  string    `json:"counter_code"`
	TicketNumber string    `json:"ticket_number"`
	Status       string    `json:"status"`
	Priority     string    `json:"priority,omitempty"`
	Blink        bool      `json:"blink"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// KioskPrintPayload is published to MQTT qflow/{branchCode}/kiosk/{deviceUid}/print.
type KioskPrintPayload struct {
	TicketNumber string    `json:"ticket_number"`
	ServiceName  string    `json:"service_name"`
	Priority     string    `json:"priority"`
	QRURL        string    `json:"qr_url"`
	ETAMinutes   int       `json:"eta_minutes"`
	IssuedAt     time.Time `json:"issued_at"`
}

// EventPublisher broadcasts domain events to WebSocket rooms (backed by Redis Pub/Sub).
type EventPublisher interface {
	PublishBranchEvent(ctx context.Context, branchID uuid.UUID, rooms []string, event EventEnvelope) error
	PublishJourneyEvent(ctx context.Context, trackingToken string, event EventEnvelope) error
}

// IoTPublisher publishes retained counter display updates and thermal print jobs via MQTT.
type IoTPublisher interface {
	PublishCounterDisplay(branchCode, counterCode string, payload CounterDisplayPayload) error
	PublishKioskPrint(branchCode, deviceUID string, payload KioskPrintPayload) error
}
