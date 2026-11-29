package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ticketSequenceModel struct {
	BranchID       uuid.UUID `gorm:"type:uuid;primaryKey;column:branch_id"`
	ServiceID      uuid.UUID `gorm:"type:uuid;primaryKey;column:service_id"`
	QueueDate      time.Time `gorm:"type:date;primaryKey;column:queue_date"`
	LastNumber     int       `gorm:"column:last_number"`
	PriorityStreak int       `gorm:"column:priority_streak"`
}

func (ticketSequenceModel) TableName() string { return "ticket_sequences" }

func (m ticketSequenceModel) toDomain() domain.TicketSequence {
	return domain.TicketSequence(m)
}

type ticketJourneyModel struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey"`
	BranchID      uuid.UUID  `gorm:"type:uuid;column:branch_id"`
	TrackingToken string     `gorm:"column:tracking_token"`
	VisitorLabel  *string    `gorm:"column:visitor_label"`
	Status        string     `gorm:"column:status"`
	StartedAt     time.Time  `gorm:"column:started_at"`
	CompletedAt   *time.Time `gorm:"column:completed_at"`
}

func (ticketJourneyModel) TableName() string { return "ticket_journeys" }

func (m ticketJourneyModel) toDomain() domain.TicketJourney {
	return domain.TicketJourney{
		ID:            m.ID,
		BranchID:      m.BranchID,
		TrackingToken: m.TrackingToken,
		VisitorLabel:  m.VisitorLabel,
		Status:        domain.JourneyStatus(m.Status),
		StartedAt:     m.StartedAt,
		CompletedAt:   m.CompletedAt,
	}
}

type ticketModel struct {
	ID                      uuid.UUID  `gorm:"type:uuid;primaryKey"`
	BranchID                uuid.UUID  `gorm:"type:uuid;column:branch_id"`
	JourneyID               uuid.UUID  `gorm:"type:uuid;column:journey_id"`
	ServiceID               uuid.UUID  `gorm:"type:uuid;column:service_id"`
	CounterID               *uuid.UUID `gorm:"type:uuid;column:counter_id"`
	TransferredFromTicketID *uuid.UUID `gorm:"type:uuid;column:transferred_from_ticket_id"`
	QueueDate               time.Time  `gorm:"type:date;column:queue_date"`
	SequenceNumber          int        `gorm:"column:sequence_number"`
	TicketNumber            string     `gorm:"column:ticket_number"`
	Priority                string     `gorm:"column:priority"`
	Status                  string     `gorm:"column:status"`
	RecallCount             int        `gorm:"column:recall_count"`
	HoldReason              *string    `gorm:"column:hold_reason"`
	LastCalledAt            *time.Time `gorm:"column:last_called_at"`
	CalledAt                *time.Time `gorm:"column:called_at"`
	ServingStartedAt        *time.Time `gorm:"column:serving_started_at"`
	HeldAt                  *time.Time `gorm:"column:held_at"`
	ResumedAt               *time.Time `gorm:"column:resumed_at"`
	SkippedAt               *time.Time `gorm:"column:skipped_at"`
	RequeuedAt              *time.Time `gorm:"column:requeued_at"`
	CompletedAt             *time.Time `gorm:"column:completed_at"`
	ServiceDurationSeconds  *int       `gorm:"column:service_duration_seconds"`
	CreatedAt               time.Time  `gorm:"column:created_at"`
	UpdatedAt               time.Time  `gorm:"column:updated_at"`
}

func (ticketModel) TableName() string { return "tickets" }

func (m ticketModel) toDomain() domain.Ticket {
	return domain.Ticket{
		ID:                      m.ID,
		BranchID:                m.BranchID,
		JourneyID:               m.JourneyID,
		ServiceID:               m.ServiceID,
		CounterID:               m.CounterID,
		TransferredFromTicketID: m.TransferredFromTicketID,
		QueueDate:               normalizeDateOnly(m.QueueDate),
		SequenceNumber:          m.SequenceNumber,
		TicketNumber:            m.TicketNumber,
		Priority:                domain.TicketPriority(m.Priority),
		Status:                  domain.TicketStatus(m.Status),
		RecallCount:             m.RecallCount,
		HoldReason:              m.HoldReason,
		LastCalledAt:            m.LastCalledAt,
		CalledAt:                m.CalledAt,
		ServingStartedAt:        m.ServingStartedAt,
		HeldAt:                  m.HeldAt,
		ResumedAt:               m.ResumedAt,
		SkippedAt:               m.SkippedAt,
		RequeuedAt:              m.RequeuedAt,
		CompletedAt:             m.CompletedAt,
		ServiceDurationSeconds:  m.ServiceDurationSeconds,
		CreatedAt:               m.CreatedAt,
		UpdatedAt:               m.UpdatedAt,
	}
}

func ticketFromDomain(t *domain.Ticket) ticketModel {
	return ticketModel{
		ID:                      t.ID,
		BranchID:                t.BranchID,
		JourneyID:               t.JourneyID,
		ServiceID:               t.ServiceID,
		CounterID:               t.CounterID,
		TransferredFromTicketID: t.TransferredFromTicketID,
		QueueDate:               normalizeDateOnly(t.QueueDate),
		SequenceNumber:          t.SequenceNumber,
		TicketNumber:            t.TicketNumber,
		Priority:                string(t.Priority),
		Status:                  string(t.Status),
		RecallCount:             t.RecallCount,
		HoldReason:              t.HoldReason,
		LastCalledAt:            t.LastCalledAt,
		CalledAt:                t.CalledAt,
		ServingStartedAt:        t.ServingStartedAt,
		HeldAt:                  t.HeldAt,
		ResumedAt:               t.ResumedAt,
		SkippedAt:               t.SkippedAt,
		RequeuedAt:              t.RequeuedAt,
		CompletedAt:             t.CompletedAt,
		ServiceDurationSeconds:  t.ServiceDurationSeconds,
		CreatedAt:               t.CreatedAt,
		UpdatedAt:               t.UpdatedAt,
	}
}

type ticketEventModel struct {
	ID         int64      `gorm:"primaryKey;autoIncrement"`
	TicketID   uuid.UUID  `gorm:"type:uuid;column:ticket_id"`
	BranchID   uuid.UUID  `gorm:"type:uuid;column:branch_id"`
	EventType  string     `gorm:"column:event_type"`
	FromStatus *string    `gorm:"column:from_status"`
	ToStatus   string     `gorm:"column:to_status"`
	ActorType  string     `gorm:"column:actor_type"`
	ActorID    string     `gorm:"column:actor_id"`
	CounterID  *uuid.UUID `gorm:"type:uuid;column:counter_id"`
	Metadata   string     `gorm:"type:jsonb;column:metadata"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
}

func (ticketEventModel) TableName() string { return "ticket_events" }

// QueueRepo implements domain.QueueStore using PostgreSQL and GORM.
type QueueRepo struct {
	db *gorm.DB
}

func NewQueueRepo(db *gorm.DB) *QueueRepo {
	return &QueueRepo{db: db}
}

func (r *QueueRepo) WithTx(ctx context.Context, fn func(tx domain.QueueTx) error) error {
	return r.db.WithContext(ctx).Transaction(func(gormTx *gorm.DB) error {
		return fn(&queueTx{tx: gormTx})
	})
}

func (r *QueueRepo) GetBranchByCode(ctx context.Context, code string) (*domain.Branch, error) {
	return NewBranchRepo(r.db).FindByCode(ctx, code)
}

func (r *QueueRepo) GetBranchByID(ctx context.Context, id uuid.UUID) (*domain.Branch, error) {
	return NewBranchRepo(r.db).FindByID(ctx, id)
}

func (r *QueueRepo) ListServicesByBranch(ctx context.Context, branchID uuid.UUID) ([]domain.Service, error) {
	return NewServiceRepo(r.db).ListByBranch(ctx, branchID)
}

func (r *QueueRepo) FindServiceByID(ctx context.Context, id uuid.UUID) (*domain.Service, error) {
	return NewServiceRepo(r.db).FindByID(ctx, id)
}

func (r *QueueRepo) FindCounterByID(ctx context.Context, id uuid.UUID) (*domain.Counter, error) {
	return NewCounterRepo(r.db).FindByID(ctx, id)
}

func (r *QueueRepo) ListCountersByBranch(ctx context.Context, branchID uuid.UUID) ([]domain.Counter, error) {
	return NewCounterRepo(r.db).ListByBranch(ctx, branchID)
}

func (r *QueueRepo) ListTicketsByBranchAndDate(ctx context.Context, branchID uuid.UUID, queueDate time.Time) ([]domain.Ticket, error) {
	var rows []ticketModel
	if err := r.db.WithContext(ctx).
		Where("branch_id = ? AND queue_date = ?", branchID, dateOnlyStr(queueDate)).
		Order("COALESCE(requeued_at, created_at) ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Ticket, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *QueueRepo) FindJourneyByToken(ctx context.Context, token string) (*domain.TicketJourney, error) {
	var row ticketJourneyModel
	err := r.db.WithContext(ctx).Where("tracking_token = ?", token).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("journey not found")
	}
	if err != nil {
		return nil, err
	}
	j := row.toDomain()
	return &j, nil
}

func (r *QueueRepo) FindJourneyByID(ctx context.Context, id uuid.UUID) (*domain.TicketJourney, error) {
	var row ticketJourneyModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("journey not found")
	}
	if err != nil {
		return nil, err
	}
	j := row.toDomain()
	return &j, nil
}

func (r *QueueRepo) ListTicketsByJourney(ctx context.Context, journeyID uuid.UUID) ([]domain.Ticket, error) {
	var rows []ticketModel
	if err := r.db.WithContext(ctx).
		Where("journey_id = ?", journeyID).
		Order("created_at ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Ticket, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (r *QueueRepo) CountWaitingByService(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&ticketModel{}).
		Where("branch_id = ? AND service_id = ? AND queue_date = ? AND status = ?",
			branchID, serviceID, dateOnlyStr(queueDate), string(domain.StatusWaiting)).
		Count(&count).Error
	return int(count), err
}

func (r *QueueRepo) CountWaitingByBranch(ctx context.Context, branchID uuid.UUID, queueDate time.Time) (map[uuid.UUID]int, error) {
	var rows []struct {
		ServiceID uuid.UUID `gorm:"column:service_id"`
		Cnt       int       `gorm:"column:cnt"`
	}
	err := r.db.WithContext(ctx).Model(&ticketModel{}).
		Select("service_id, COUNT(*) AS cnt").
		Where("branch_id = ? AND queue_date = ? AND status = ?",
			branchID, dateOnlyStr(queueDate), string(domain.StatusWaiting)).
		Group("service_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		out[row.ServiceID] = row.Cnt
	}
	return out, nil
}

func (r *QueueRepo) CountWaitingAhead(ctx context.Context, ticket *domain.Ticket) (int, error) {
	return countWaitingAheadDB(r.db.WithContext(ctx), ticket)
}

func (r *QueueRepo) GetETABaseMetrics(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (*domain.ETABaseMetrics, error) {
	var stats struct {
		CompletedCount int     `gorm:"column:completed_count"`
		AvgDuration    float64 `gorm:"column:avg_duration"`
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT
			COUNT(*) AS completed_count,
			COALESCE(ROUND(AVG(service_duration_seconds)), 0) AS avg_duration
		FROM (
			SELECT service_duration_seconds
			FROM tickets
			WHERE branch_id = ?
			  AND service_id = ?
			  AND queue_date = ?
			  AND status IN ('COMPLETED', 'TRANSFERRED')
			  AND service_duration_seconds IS NOT NULL
			ORDER BY completed_at DESC
			LIMIT 20
		) recent
	`, branchID, serviceID, dateOnlyStr(queueDate)).Scan(&stats).Error
	if err != nil {
		return nil, err
	}

	var activeCounters int64
	err = r.db.WithContext(ctx).Raw(`
		SELECT COUNT(*)
		FROM counters c
		JOIN counter_services cs ON cs.counter_id = c.id
		WHERE c.branch_id = ?
		  AND cs.service_id = ?
		  AND c.status = 'OPEN'
	`, branchID, serviceID).Scan(&activeCounters).Error
	if err != nil {
		return nil, err
	}

	return &domain.ETABaseMetrics{
		AvgDurationSeconds: int(stats.AvgDuration),
		CompletedCount:     stats.CompletedCount,
		ActiveCounters:     int(activeCounters),
	}, nil
}

type queueTx struct {
	tx *gorm.DB
}

func (q *queueTx) GetBranchByID(ctx context.Context, id uuid.UUID) (*domain.Branch, error) {
	return NewBranchRepo(q.tx).FindByID(ctx, id)
}

func (q *queueTx) GetBranchByCode(ctx context.Context, code string) (*domain.Branch, error) {
	return NewBranchRepo(q.tx).FindByCode(ctx, code)
}

func (q *queueTx) GetServiceByID(ctx context.Context, id uuid.UUID) (*domain.Service, error) {
	return NewServiceRepo(q.tx).FindByID(ctx, id)
}

func (q *queueTx) LockCounterForUpdate(ctx context.Context, counterID uuid.UUID) (*domain.Counter, error) {
	var row counterModel
	err := q.tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", counterID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("counter not found")
	}
	if err != nil {
		return nil, err
	}

	var mappings []counterServiceModel
	if err := q.tx.WithContext(ctx).
		Where("counter_id = ?", counterID).
		Order("priority_weight DESC, service_id ASC").
		Find(&mappings).Error; err != nil {
		return nil, err
	}
	serviceIDs := make([]uuid.UUID, 0, len(mappings))
	for _, m := range mappings {
		serviceIDs = append(serviceIDs, m.ServiceID)
	}
	c := row.toDomain(serviceIDs)
	return &c, nil
}

func (q *queueTx) UpdateCounterCurrentTicket(ctx context.Context, counterID uuid.UUID, ticketID *uuid.UUID, updatedAt time.Time) error {
	return q.tx.WithContext(ctx).
		Model(&counterModel{}).
		Where("id = ?", counterID).
		Updates(map[string]any{
			"current_ticket_id": ticketID,
			"updated_at":        updatedAt,
		}).Error
}

func (q *queueTx) NextSequenceAtomic(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (int, error) {
	var lastNumber int
	err := q.tx.WithContext(ctx).Raw(`
		INSERT INTO ticket_sequences (branch_id, service_id, queue_date, last_number, priority_streak)
		VALUES (?, ?, ?, 1, 0)
		ON CONFLICT (branch_id, service_id, queue_date)
		DO UPDATE SET last_number = ticket_sequences.last_number + 1
		RETURNING last_number
	`, branchID, serviceID, dateOnlyStr(queueDate)).Scan(&lastNumber).Error
	if err != nil {
		return 0, err
	}
	return lastNumber, nil
}

func (q *queueTx) LockSequencesForUpdate(ctx context.Context, branchID uuid.UUID, serviceIDs []uuid.UUID, queueDate time.Time) ([]domain.TicketSequence, error) {
	if len(serviceIDs) == 0 {
		return nil, nil
	}
	var rows []ticketSequenceModel
	err := q.tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("branch_id = ? AND service_id IN ? AND queue_date = ?", branchID, serviceIDs, dateOnlyStr(queueDate)).
		Order("service_id ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.TicketSequence, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (q *queueTx) UpdatePriorityStreak(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time, streak int) error {
	return q.tx.WithContext(ctx).
		Model(&ticketSequenceModel{}).
		Where("branch_id = ? AND service_id = ? AND queue_date = ?", branchID, serviceID, dateOnlyStr(queueDate)).
		Update("priority_streak", streak).Error
}

func (q *queueTx) CreateJourney(ctx context.Context, journey *domain.TicketJourney) error {
	model := ticketJourneyModel{
		ID:            journey.ID,
		BranchID:      journey.BranchID,
		TrackingToken: journey.TrackingToken,
		VisitorLabel:  journey.VisitorLabel,
		Status:        string(journey.Status),
		StartedAt:     journey.StartedAt,
		CompletedAt:   journey.CompletedAt,
	}
	return q.tx.WithContext(ctx).Create(&model).Error
}

func (q *queueTx) FindJourneyByID(ctx context.Context, id uuid.UUID) (*domain.TicketJourney, error) {
	var row ticketJourneyModel
	err := q.tx.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("journey not found")
	}
	if err != nil {
		return nil, err
	}
	j := row.toDomain()
	return &j, nil
}

func (q *queueTx) UpdateJourneyStatus(ctx context.Context, journeyID uuid.UUID, status domain.JourneyStatus, completedAt *time.Time) error {
	return q.tx.WithContext(ctx).
		Model(&ticketJourneyModel{}).
		Where("id = ?", journeyID).
		Updates(map[string]any{
			"status":       string(status),
			"completed_at": completedAt,
		}).Error
}

func (q *queueTx) CreateTicket(ctx context.Context, ticket *domain.Ticket) error {
	model := ticketFromDomain(ticket)
	if err := q.tx.WithContext(ctx).Create(&model).Error; err != nil {
		return err
	}
	*ticket = model.toDomain()
	return nil
}

func (q *queueTx) FindTicketByID(ctx context.Context, ticketID uuid.UUID) (*domain.Ticket, error) {
	var row ticketModel
	err := q.tx.WithContext(ctx).
		Where("id = ?", ticketID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("ticket not found")
	}
	if err != nil {
		return nil, err
	}
	t := row.toDomain()
	return &t, nil
}

func (q *queueTx) LockTicketForUpdate(ctx context.Context, ticketID uuid.UUID) (*domain.Ticket, error) {
	var row ticketModel
	err := q.tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", ticketID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound("ticket not found")
	}
	if err != nil {
		return nil, err
	}
	t := row.toDomain()
	return &t, nil
}

func (q *queueTx) UpdateTicket(ctx context.Context, ticket *domain.Ticket) error {
	model := ticketFromDomain(ticket)
	return q.tx.WithContext(ctx).
		Model(&ticketModel{}).
		Where("id = ?", ticket.ID).
		Updates(map[string]any{
			"counter_id":               model.CounterID,
			"status":                   model.Status,
			"recall_count":             model.RecallCount,
			"hold_reason":              model.HoldReason,
			"last_called_at":           model.LastCalledAt,
			"called_at":                model.CalledAt,
			"serving_started_at":       model.ServingStartedAt,
			"held_at":                  model.HeldAt,
			"resumed_at":               model.ResumedAt,
			"skipped_at":               model.SkippedAt,
			"requeued_at":              model.RequeuedAt,
			"completed_at":             model.CompletedAt,
			"service_duration_seconds": model.ServiceDurationSeconds,
			"updated_at":               model.UpdatedAt,
		}).Error
}

func (q *queueTx) ClaimNextWaitingTicket(ctx context.Context, branchID uuid.UUID, queueDate time.Time, candidates []domain.ServicePriorityCandidate) (*domain.Ticket, error) {
	if len(candidates) == 0 {
		return nil, domain.ErrQueueEmpty("no waiting tickets available")
	}

	clauses := make([]string, 0, len(candidates))
	args := make([]any, 0, 3+len(candidates)*2)
	args = append(args, branchID, dateOnlyStr(queueDate), string(domain.StatusWaiting))
	for _, c := range candidates {
		clauses = append(clauses, "(service_id = ? AND priority = ?)")
		args = append(args, c.ServiceID, string(c.Priority))
	}

	var row ticketModel
	err := q.tx.WithContext(ctx).
		Clauses(clause.Locking{
			Strength: "UPDATE",
			Options:  "SKIP LOCKED",
		}).
		Where("branch_id = ? AND queue_date = ? AND status = ? AND ("+strings.Join(clauses, " OR ")+")", args...).
		Order("COALESCE(requeued_at, created_at) ASC, id ASC").
		Limit(1).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrQueueEmpty("no waiting tickets available")
	}
	if err != nil {
		return nil, err
	}
	t := row.toDomain()
	return &t, nil
}

func (q *queueTx) CountActiveTicketsInJourney(ctx context.Context, journeyID uuid.UUID) (int, error) {
	var count int64
	err := q.tx.WithContext(ctx).Model(&ticketModel{}).
		Where("journey_id = ? AND status NOT IN ?", journeyID, []string{
			string(domain.StatusCompleted),
			string(domain.StatusTransferred),
			string(domain.StatusCancelled),
		}).
		Count(&count).Error
	return int(count), err
}

func (q *queueTx) CountWaitingAhead(ctx context.Context, ticket *domain.Ticket) (int, error) {
	return countWaitingAheadDB(q.tx.WithContext(ctx), ticket)
}

func (q *queueTx) InsertTicketEvent(ctx context.Context, event *domain.TicketEvent) error {
	metaBytes := []byte("{}")
	if len(event.Metadata) > 0 {
		var err error
		metaBytes, err = json.Marshal(event.Metadata)
		if err != nil {
			return err
		}
	}

	var fromStatus *string
	if event.FromStatus != nil {
		s := string(*event.FromStatus)
		fromStatus = &s
	}

	model := ticketEventModel{
		TicketID:   event.TicketID,
		BranchID:   event.BranchID,
		EventType:  event.EventType,
		FromStatus: fromStatus,
		ToStatus:   string(event.ToStatus),
		ActorType:  string(event.ActorType),
		ActorID:    event.ActorID,
		CounterID:  event.CounterID,
		Metadata:   string(metaBytes),
		CreatedAt:  event.CreatedAt,
	}
	if err := q.tx.WithContext(ctx).Create(&model).Error; err != nil {
		return err
	}
	event.ID = model.ID
	return nil
}

func countWaitingAheadDB(db *gorm.DB, ticket *domain.Ticket) (int, error) {
	orderAt := ticket.CreatedAt
	if ticket.RequeuedAt != nil {
		orderAt = *ticket.RequeuedAt
	}
	rank := priorityRank(ticket.Priority)

	var count int64
	err := db.Raw(`
		SELECT COUNT(*)
		FROM tickets
		WHERE branch_id = ?
		  AND service_id = ?
		  AND queue_date = ?
		  AND status = 'WAITING'
		  AND id <> ?
		  AND (
			(CASE priority WHEN 'EMERGENCY' THEN 3 WHEN 'PRIORITY' THEN 2 ELSE 1 END) > ?
			OR (
				(CASE priority WHEN 'EMERGENCY' THEN 3 WHEN 'PRIORITY' THEN 2 ELSE 1 END) = ?
				AND (
					COALESCE(requeued_at, created_at) < ?
					OR (COALESCE(requeued_at, created_at) = ? AND id < ?)
				)
			)
		  )
	`, ticket.BranchID, ticket.ServiceID, dateOnlyStr(ticket.QueueDate), ticket.ID,
		rank, rank, orderAt, orderAt, ticket.ID).Scan(&count).Error
	return int(count), err
}

func priorityRank(p domain.TicketPriority) int {
	switch p {
	case domain.PriorityEmergency:
		return 3
	case domain.PriorityPriority:
		return 2
	default:
		return 1
	}
}

func dateOnlyStr(t time.Time) string {
	return t.Format("2006-01-02")
}

func normalizeDateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
