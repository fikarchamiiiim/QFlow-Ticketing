package domain

import (
	"time"

	"github.com/google/uuid"
)

// HourlyBucket represents ticket volume within a single local hour (0..23).
type HourlyBucket struct {
	Hour  int `json:"hour"`
	Count int `json:"count"`
}

// CounterPerformance summarizes tickets handled and average service duration per counter.
type CounterPerformance struct {
	CounterID         uuid.UUID `json:"counter_id"`
	CounterCode       string    `json:"counter_code"`
	CounterName       string    `json:"counter_name"`
	TicketsServed     int       `json:"tickets_served"`
	AvgServiceSeconds int       `json:"avg_service_seconds"`
}

// ServiceAnalyticsBreakdown summarizes ticket counts and SLAs per service.
type ServiceAnalyticsBreakdown struct {
	ServiceID         uuid.UUID `json:"service_id"`
	ServiceCode       string    `json:"service_code"`
	ServiceName       string    `json:"service_name"`
	TotalTickets      int       `json:"total_tickets"`
	CompletedTickets  int       `json:"completed_tickets"`
	SkippedTickets    int       `json:"skipped_tickets"`
	AvgWaitSeconds    int       `json:"avg_wait_seconds"`
	AvgServiceSeconds int       `json:"avg_service_seconds"`
}

// AnalyticsSummary holds daily/date-range operational metrics for a branch.
type AnalyticsSummary struct {
	BranchID           uuid.UUID                   `json:"branch_id"`
	From               string                      `json:"from"`
	To                 string                      `json:"to"`
	TotalTickets       int                         `json:"total_tickets"`
	CompletedTickets   int                         `json:"completed_tickets"`
	SkippedTickets     int                         `json:"skipped_tickets"`
	CancelledTickets   int                         `json:"cancelled_tickets"`
	WaitingTickets     int                         `json:"waiting_tickets"`
	NoShowRatePercent  float64                     `json:"no_show_rate_percent"`
	AvgWaitSeconds     int                         `json:"avg_wait_seconds"`
	AvgServiceSeconds  int                         `json:"avg_service_seconds"`
	HourlyDistribution []HourlyBucket              `json:"hourly_distribution"`
	CounterPerformance []CounterPerformance        `json:"counter_performance"`
	ServiceBreakdown   []ServiceAnalyticsBreakdown `json:"service_breakdown"`
}

// TicketExportRow represents one row in the analytics CSV export.
type TicketExportRow struct {
	QueueDate              string
	TicketNumber           string
	ServiceCode            string
	ServiceName            string
	CounterCode            string
	Priority               TicketPriority
	Status                 TicketStatus
	WaitSeconds            *int
	ServiceDurationSeconds *int
	CreatedAt              time.Time
	CalledAt               *time.Time
	CompletedAt            *time.Time
}
