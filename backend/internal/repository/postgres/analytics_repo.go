package postgres

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
)

// AnalyticsRepo implements domain.AnalyticsRepository using indexed PostgreSQL queries on tickets.
type AnalyticsRepo struct {
	db *gorm.DB
}

func NewAnalyticsRepo(db *gorm.DB) *AnalyticsRepo {
	return &AnalyticsRepo{db: db}
}

func (r *AnalyticsRepo) GetSummary(
	ctx context.Context,
	branchID uuid.UUID,
	timezone string,
	fromDate, toDate time.Time,
) (*domain.AnalyticsSummary, error) {
	fromStr := dateOnlyStr(fromDate)
	toStr := dateOnlyStr(toDate)

	var totals struct {
		Total     int     `gorm:"column:total_tickets"`
		Completed int     `gorm:"column:completed_tickets"`
		Skipped   int     `gorm:"column:skipped_tickets"`
		Cancelled int     `gorm:"column:cancelled_tickets"`
		Waiting   int     `gorm:"column:waiting_tickets"`
		AvgWait   float64 `gorm:"column:avg_wait_seconds"`
		AvgServ   float64 `gorm:"column:avg_service_seconds"`
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT
			COUNT(*) AS total_tickets,
			COUNT(*) FILTER (WHERE status IN ('COMPLETED', 'TRANSFERRED')) AS completed_tickets,
			COUNT(*) FILTER (WHERE status = 'SKIPPED') AS skipped_tickets,
			COUNT(*) FILTER (WHERE status = 'CANCELLED') AS cancelled_tickets,
			COUNT(*) FILTER (WHERE status = 'WAITING') AS waiting_tickets,
			COALESCE(AVG(EXTRACT(EPOCH FROM (called_at - created_at))) FILTER (WHERE called_at IS NOT NULL), 0) AS avg_wait_seconds,
			COALESCE(AVG(service_duration_seconds) FILTER (WHERE service_duration_seconds IS NOT NULL), 0) AS avg_service_seconds
		FROM tickets
		WHERE branch_id = ?
		  AND queue_date BETWEEN ? AND ?
	`, branchID, fromStr, toStr).Scan(&totals).Error
	if err != nil {
		return nil, err
	}

	noShowRate := 0.0
	if totals.Total > 0 {
		noShowRate = math.Round((float64(totals.Skipped)/float64(totals.Total))*10000) / 100
	}

	// Hourly distribution in branch local timezone
	var rawHours []struct {
		Hour  int `gorm:"column:hr"`
		Count int `gorm:"column:cnt"`
	}
	err = r.db.WithContext(ctx).Raw(`
		SELECT
			EXTRACT(HOUR FROM created_at AT TIME ZONE ?)::int AS hr,
			COUNT(*)::int AS cnt
		FROM tickets
		WHERE branch_id = ?
		  AND queue_date BETWEEN ? AND ?
		GROUP BY hr
		ORDER BY hr ASC
	`, timezone, branchID, fromStr, toStr).Scan(&rawHours).Error
	if err != nil {
		return nil, err
	}

	hourCounts := make(map[int]int, len(rawHours))
	for _, h := range rawHours {
		hourCounts[h.Hour] = h.Count
	}
	hourly := make([]domain.HourlyBucket, 0, 24)
	for h := range 24 {
		hourly = append(hourly, domain.HourlyBucket{
			Hour:  h,
			Count: hourCounts[h],
		})
	}

	// Counter performance
	var counterRows []struct {
		CounterID         uuid.UUID `gorm:"column:counter_id"`
		CounterCode       string    `gorm:"column:counter_code"`
		CounterName       string    `gorm:"column:counter_name"`
		TicketsServed     int       `gorm:"column:tickets_served"`
		AvgServiceSeconds float64   `gorm:"column:avg_service_seconds"`
	}
	err = r.db.WithContext(ctx).Raw(`
		SELECT
			c.id AS counter_id,
			c.code AS counter_code,
			c.name AS counter_name,
			COUNT(t.id) FILTER (WHERE t.status IN ('COMPLETED', 'TRANSFERRED')) AS tickets_served,
			COALESCE(AVG(t.service_duration_seconds) FILTER (WHERE t.service_duration_seconds IS NOT NULL), 0) AS avg_service_seconds
		FROM counters c
		LEFT JOIN tickets t
		  ON t.counter_id = c.id
		 AND t.branch_id = ?
		 AND t.queue_date BETWEEN ? AND ?
		WHERE c.branch_id = ?
		GROUP BY c.id, c.code, c.name
		ORDER BY c.code ASC
	`, branchID, fromStr, toStr, branchID).Scan(&counterRows).Error
	if err != nil {
		return nil, err
	}
	counterPerf := make([]domain.CounterPerformance, 0, len(counterRows))
	for _, cr := range counterRows {
		counterPerf = append(counterPerf, domain.CounterPerformance{
			CounterID:         cr.CounterID,
			CounterCode:       cr.CounterCode,
			CounterName:       cr.CounterName,
			TicketsServed:     cr.TicketsServed,
			AvgServiceSeconds: int(math.Round(cr.AvgServiceSeconds)),
		})
	}

	// Service breakdown
	var svcRows []struct {
		ServiceID         uuid.UUID `gorm:"column:service_id"`
		ServiceCode       string    `gorm:"column:service_code"`
		ServiceName       string    `gorm:"column:service_name"`
		TotalTickets      int       `gorm:"column:total_tickets"`
		CompletedTickets  int       `gorm:"column:completed_tickets"`
		SkippedTickets    int       `gorm:"column:skipped_tickets"`
		AvgWaitSeconds    float64   `gorm:"column:avg_wait_seconds"`
		AvgServiceSeconds float64   `gorm:"column:avg_service_seconds"`
	}
	err = r.db.WithContext(ctx).Raw(`
		SELECT
			s.id AS service_id,
			s.code AS service_code,
			s.name AS service_name,
			COUNT(t.id) AS total_tickets,
			COUNT(t.id) FILTER (WHERE t.status IN ('COMPLETED', 'TRANSFERRED')) AS completed_tickets,
			COUNT(t.id) FILTER (WHERE t.status = 'SKIPPED') AS skipped_tickets,
			COALESCE(AVG(EXTRACT(EPOCH FROM (t.called_at - t.created_at))) FILTER (WHERE t.called_at IS NOT NULL), 0) AS avg_wait_seconds,
			COALESCE(AVG(t.service_duration_seconds) FILTER (WHERE t.service_duration_seconds IS NOT NULL), 0) AS avg_service_seconds
		FROM services s
		LEFT JOIN tickets t
		  ON t.service_id = s.id
		 AND t.branch_id = ?
		 AND t.queue_date BETWEEN ? AND ?
		WHERE s.branch_id = ?
		GROUP BY s.id, s.code, s.name, s.prefix
		ORDER BY s.prefix ASC
	`, branchID, fromStr, toStr, branchID).Scan(&svcRows).Error
	if err != nil {
		return nil, err
	}
	svcBreakdown := make([]domain.ServiceAnalyticsBreakdown, 0, len(svcRows))
	for _, sr := range svcRows {
		svcBreakdown = append(svcBreakdown, domain.ServiceAnalyticsBreakdown{
			ServiceID:         sr.ServiceID,
			ServiceCode:       sr.ServiceCode,
			ServiceName:       sr.ServiceName,
			TotalTickets:      sr.TotalTickets,
			CompletedTickets:  sr.CompletedTickets,
			SkippedTickets:    sr.SkippedTickets,
			AvgWaitSeconds:    int(math.Round(sr.AvgWaitSeconds)),
			AvgServiceSeconds: int(math.Round(sr.AvgServiceSeconds)),
		})
	}

	return &domain.AnalyticsSummary{
		BranchID:           branchID,
		From:               fromStr,
		To:                 toStr,
		TotalTickets:       totals.Total,
		CompletedTickets:   totals.Completed,
		SkippedTickets:     totals.Skipped,
		CancelledTickets:   totals.Cancelled,
		WaitingTickets:     totals.Waiting,
		NoShowRatePercent:  noShowRate,
		AvgWaitSeconds:     int(math.Round(totals.AvgWait)),
		AvgServiceSeconds:  int(math.Round(totals.AvgServ)),
		HourlyDistribution: hourly,
		CounterPerformance: counterPerf,
		ServiceBreakdown:   svcBreakdown,
	}, nil
}

func (r *AnalyticsRepo) ListExportRows(
	ctx context.Context,
	branchID uuid.UUID,
	fromDate, toDate time.Time,
) ([]domain.TicketExportRow, error) {
	var rows []struct {
		QueueDate              time.Time  `gorm:"column:queue_date"`
		TicketNumber           string     `gorm:"column:ticket_number"`
		ServiceCode            string     `gorm:"column:service_code"`
		ServiceName            string     `gorm:"column:service_name"`
		CounterCode            *string    `gorm:"column:counter_code"`
		Priority               string     `gorm:"column:priority"`
		Status                 string     `gorm:"column:status"`
		WaitSeconds            *float64   `gorm:"column:wait_seconds"`
		ServiceDurationSeconds *int       `gorm:"column:service_duration_seconds"`
		CreatedAt              time.Time  `gorm:"column:created_at"`
		CalledAt               *time.Time `gorm:"column:called_at"`
		CompletedAt            *time.Time `gorm:"column:completed_at"`
	}

	err := r.db.WithContext(ctx).Raw(`
		SELECT
			t.queue_date,
			t.ticket_number,
			s.code AS service_code,
			s.name AS service_name,
			c.code AS counter_code,
			t.priority,
			t.status,
			CASE WHEN t.called_at IS NOT NULL THEN EXTRACT(EPOCH FROM (t.called_at - t.created_at)) ELSE NULL END AS wait_seconds,
			t.service_duration_seconds,
			t.created_at,
			t.called_at,
			t.completed_at
		FROM tickets t
		JOIN services s ON s.id = t.service_id
		LEFT JOIN counters c ON c.id = t.counter_id
		WHERE t.branch_id = ?
		  AND t.queue_date BETWEEN ? AND ?
		ORDER BY t.queue_date ASC, t.created_at ASC
	`, branchID, dateOnlyStr(fromDate), dateOnlyStr(toDate)).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	out := make([]domain.TicketExportRow, 0, len(rows))
	for _, row := range rows {
		var waitSec *int
		if row.WaitSeconds != nil {
			v := int(math.Round(*row.WaitSeconds))
			if v < 0 {
				v = 0
			}
			waitSec = &v
		}
		counterCode := ""
		if row.CounterCode != nil {
			counterCode = *row.CounterCode
		}
		out = append(out, domain.TicketExportRow{
			QueueDate:              row.QueueDate.Format("2006-01-02"),
			TicketNumber:           row.TicketNumber,
			ServiceCode:            row.ServiceCode,
			ServiceName:            row.ServiceName,
			CounterCode:            counterCode,
			Priority:               domain.TicketPriority(row.Priority),
			Status:                 domain.TicketStatus(row.Status),
			WaitSeconds:            waitSec,
			ServiceDurationSeconds: row.ServiceDurationSeconds,
			CreatedAt:              row.CreatedAt,
			CalledAt:               row.CalledAt,
			CompletedAt:            row.CompletedAt,
		})
	}
	return out, nil
}
