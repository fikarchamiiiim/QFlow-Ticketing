package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/metrics"
)

// IssueTicketInput contains parameters to issue a new queue ticket at Kiosk.
type IssueTicketInput struct {
	ServiceID      uuid.UUID
	Priority       domain.TicketPriority
	VisitorLabel   *string
	PrintDeviceUID string
}

// QueueService implements the core queue engine, priority anti-starvation, and patient journey workflows.
type QueueService struct {
	store  domain.QueueStore
	eta    *ETACalculator
	events domain.EventPublisher
	iot    domain.IoTPublisher
	now    func() time.Time
}

func NewQueueService(store domain.QueueStore, eta *ETACalculator) *QueueService {
	return &QueueService{
		store: store,
		eta:   eta,
		now:   time.Now,
	}
}

// SetPublishers wires optional post-commit WebSocket and MQTT publishers.
func (s *QueueService) SetPublishers(events domain.EventPublisher, iot domain.IoTPublisher) {
	s.events = events
	s.iot = iot
}

// GenerateTrackingToken generates a cryptographically random 22-character URL-safe token.
func GenerateTrackingToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate tracking token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// SelectPriorityOrder returns the preferred and fallback priority buckets under Weighted Fair Queuing.
func SelectPriorityOrder(priorityStreak, ratioLimit int) (domain.TicketPriority, domain.TicketPriority) {
	if ratioLimit < 1 {
		ratioLimit = 2
	}
	if priorityStreak < ratioLimit {
		return domain.PriorityPriority, domain.PriorityRegular
	}
	return domain.PriorityRegular, domain.PriorityPriority
}

// IsServiceOpenAt checks whether localNow falls within [openTimeStr, closeTimeStr).
// Equal open and close times represent 24-hour operation; close < open represents an overnight window.
func IsServiceOpenAt(localNow time.Time, openTimeStr, closeTimeStr string) bool {
	openT, err := parseClockTime(openTimeStr)
	if err != nil {
		return false
	}
	closeT, err := parseClockTime(closeTimeStr)
	if err != nil {
		return false
	}
	curSecs := localNow.Hour()*3600 + localNow.Minute()*60 + localNow.Second()
	openSecs := openT.Hour()*3600 + openT.Minute()*60 + openT.Second()
	closeSecs := closeT.Hour()*3600 + closeT.Minute()*60 + closeT.Second()
	if openSecs == closeSecs {
		return true
	}
	if closeSecs < openSecs {
		return curSecs >= openSecs || curSecs < closeSecs
	}
	return curSecs >= openSecs && curSecs < closeSecs
}

// BranchLocalDate resolves the branch's current local timestamp and normalized UTC date-only queue_date.
func BranchLocalDate(now time.Time, tz string) (time.Time, time.Time, error) {
	if strings.TrimSpace(tz) == "" {
		tz = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	localNow := now.In(loc)
	queueDate := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	return localNow, queueDate, nil
}

func (s *QueueService) GetKioskMenu(ctx context.Context, branchCode string) (*domain.KioskMenuResult, error) {
	branch, err := s.store.GetBranchByCode(ctx, strings.ToUpper(strings.TrimSpace(branchCode)))
	if err != nil {
		return nil, err
	}

	localNow, queueDate, err := BranchLocalDate(s.now(), branch.Timezone)
	if err != nil {
		return nil, err
	}

	services, err := s.store.ListServicesByBranch(ctx, branch.ID)
	if err != nil {
		return nil, err
	}

	waitingByService, err := s.store.CountWaitingByBranch(ctx, branch.ID, queueDate)
	if err != nil {
		return nil, err
	}

	items := make([]domain.KioskServiceMenuItem, 0, len(services))
	for _, svc := range services {
		waiting := waitingByService[svc.ID]
		isOpen := branch.IsActive && svc.IsActive && IsServiceOpenAt(localNow, svc.OpenTime, svc.CloseTime)

		etaSeconds := 0
		if s.eta != nil {
			etaSeconds, err = s.eta.CalculateForPosition(ctx, branch.ID, svc, queueDate, waiting+1)
			if err != nil {
				return nil, err
			}
		}

		items = append(items, domain.KioskServiceMenuItem{
			Service:      svc,
			IsOpenNow:    isOpen,
			WaitingCount: waiting,
			ETASeconds:   etaSeconds,
			ETAMinutes:   secondsToMinutesCeil(etaSeconds),
		})
	}

	return &domain.KioskMenuResult{
		Branch:   *branch,
		Services: items,
	}, nil
}

func (s *QueueService) IssueTicket(ctx context.Context, actor *domain.Actor, branchCode string, in IssueTicketInput) (*domain.IssuedTicketResult, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	priority := in.Priority
	if priority == "" {
		priority = domain.PriorityRegular
	}
	if !priority.IsValid() {
		return nil, domain.ErrValidation("invalid priority (must be EMERGENCY, PRIORITY, or REGULAR)", map[string]any{"field": "priority"})
	}

	normalizedCode := strings.ToUpper(strings.TrimSpace(branchCode))
	var (
		issuedTicket  domain.Ticket
		issuedJourney domain.TicketJourney
		targetService domain.Service
		targetBranch  domain.Branch
		queueDate     time.Time
		queuePosition int
	)

	nowUTC := s.now().UTC()
	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		branch, err := tx.GetBranchByCode(ctx, normalizedCode)
		if err != nil {
			return err
		}
		if err := ensureBranchAccess(actor, branch.ID); err != nil {
			return err
		}
		switch actor.Role {
		case domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff, domain.RoleKioskDevice, domain.RoleIoTHardware:
		default:
			return domain.ErrForbidden("actor role is not permitted to issue tickets")
		}
		if !branch.IsActive {
			return domain.ErrBranchClosed("branch is currently inactive")
		}
		targetBranch = *branch

		svc, err := tx.GetServiceByID(ctx, in.ServiceID)
		if err != nil {
			return err
		}
		if svc.BranchID != branch.ID {
			return domain.ErrValidation("service does not belong to branch", map[string]any{"field": "service_id"})
		}
		if !svc.IsActive {
			return domain.ErrServiceClosed("service is currently inactive", map[string]any{"service_id": svc.ID})
		}

		localNow, qDate, err := BranchLocalDate(nowUTC, branch.Timezone)
		if err != nil {
			return err
		}
		if !IsServiceOpenAt(localNow, svc.OpenTime, svc.CloseTime) {
			return domain.ErrServiceClosed("service is outside operating hours", map[string]any{
				"open_time":  svc.OpenTime,
				"close_time": svc.CloseTime,
				"timezone":   branch.Timezone,
			})
		}
		queueDate = qDate
		targetService = *svc

		seqNum, err := tx.NextSequenceAtomic(ctx, branch.ID, svc.ID, queueDate)
		if err != nil {
			return err
		}

		token, err := GenerateTrackingToken()
		if err != nil {
			return err
		}

		journey := &domain.TicketJourney{
			ID:            uuid.New(),
			BranchID:      branch.ID,
			TrackingToken: token,
			VisitorLabel:  in.VisitorLabel,
			Status:        domain.JourneyActive,
			StartedAt:     nowUTC,
		}
		if err := tx.CreateJourney(ctx, journey); err != nil {
			return err
		}
		issuedJourney = *journey

		ticket := &domain.Ticket{
			ID:             uuid.New(),
			BranchID:       branch.ID,
			JourneyID:      journey.ID,
			ServiceID:      svc.ID,
			QueueDate:      queueDate,
			SequenceNumber: seqNum,
			TicketNumber:   formatTicketNumber(svc.Prefix, seqNum),
			Priority:       priority,
			Status:         domain.StatusWaiting,
			CreatedAt:      nowUTC,
			UpdatedAt:      nowUTC,
		}
		if err := tx.CreateTicket(ctx, ticket); err != nil {
			return err
		}
		issuedTicket = *ticket

		ahead, err := tx.CountWaitingAhead(ctx, ticket)
		if err != nil {
			return err
		}
		queuePosition = ahead + 1

		actorType, actorID := actorIdentity(actor)
		return tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:  ticket.ID,
			BranchID:  branch.ID,
			EventType: "TICKET_CREATED",
			ToStatus:  domain.StatusWaiting,
			ActorType: actorType,
			ActorID:   actorID,
			Metadata: map[string]any{
				"ticket_number": ticket.TicketNumber,
				"priority":      ticket.Priority,
				"service_id":    svc.ID.String(),
			},
			CreatedAt: nowUTC,
		})
	})
	if err != nil {
		return nil, err
	}

	etaSeconds := 0
	if s.eta != nil {
		etaSeconds, err = s.eta.CalculateForPosition(ctx, targetBranch.ID, targetService, queueDate, queuePosition)
		if err != nil {
			return nil, err
		}
	}

	etaMinutes := secondsToMinutesCeil(etaSeconds)
	res := &domain.IssuedTicketResult{
		Ticket: issuedTicket,
		Journey: domain.JourneySummary{
			ID:            issuedJourney.ID,
			TrackingToken: issuedJourney.TrackingToken,
			Status:        issuedJourney.Status,
			TrackURL:      "/track/" + issuedJourney.TrackingToken,
		},
		Service:       targetService,
		QueuePosition: queuePosition,
		ETASeconds:    etaSeconds,
		ETAMinutes:    etaMinutes,
	}

	// Post-commit WS, Metrics & IoT print broadcast
	metrics.RecordTicketIssued(targetBranch.ID.String(), targetService.Code, string(issuedTicket.Priority))
	waitingCount, _ := s.store.CountWaitingByService(ctx, targetBranch.ID, targetService.ID, queueDate)
	s.publishBranchEvent(ctx, targetBranch.ID, []string{
		branchDisplayRoom(targetBranch.ID),
		branchStaffRoom(targetBranch.ID),
	}, domain.EventTicketCreated, map[string]any{
		"ticket_id":     issuedTicket.ID,
		"ticket_number": issuedTicket.TicketNumber,
		"service_id":    targetService.ID,
		"service_code":  targetService.Code,
		"service_name":  targetService.Name,
		"priority":      issuedTicket.Priority,
		"waiting_count": waitingCount,
		"ticket":        issuedTicket,
	})

	if s.iot != nil && in.PrintDeviceUID != "" {
		_ = s.iot.PublishKioskPrint(targetBranch.Code, in.PrintDeviceUID, domain.KioskPrintPayload{
			TicketNumber: issuedTicket.TicketNumber,
			ServiceName:  targetService.Name,
			Priority:     string(issuedTicket.Priority),
			QRURL:        res.Journey.TrackURL,
			ETAMinutes:   etaMinutes,
			IssuedAt:     issuedTicket.CreatedAt,
		})
	}

	return res, nil
}

func (s *QueueService) CallNextTicket(ctx context.Context, actor *domain.Actor, counterID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var (
		claimed       *domain.Ticket
		branchCode    string
		counterSnap   domain.Counter
		serviceSnap   domain.Service
		trackingToken string
	)

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		counter, err := tx.LockCounterForUpdate(ctx, counterID)
		if err != nil {
			return err
		}
		if err := ensureCounterOperator(actor, counter); err != nil {
			return err
		}
		if counter.Status != domain.CounterStatusOpen {
			return domain.ErrCounterNotOpen("counter must be OPEN to call next ticket", map[string]any{"status": counter.Status})
		}
		if counter.CurrentTicketID != nil {
			return domain.ErrCounterBusy("counter already holds an active ticket", map[string]any{"current_ticket_id": counter.CurrentTicketID})
		}
		if len(counter.ServiceIDs) == 0 {
			return domain.ErrQueueEmpty("counter has no assigned services")
		}

		branch, err := tx.GetBranchByID(ctx, counter.BranchID)
		if err != nil {
			return err
		}
		branchCode = branch.Code
		counterSnap = *counter

		_, queueDate, err := BranchLocalDate(nowUTC, branch.Timezone)
		if err != nil {
			return err
		}

		seqs, err := tx.LockSequencesForUpdate(ctx, branch.ID, counter.ServiceIDs, queueDate)
		if err != nil {
			return err
		}
		seqByService := make(map[uuid.UUID]domain.TicketSequence, len(seqs))
		for _, seq := range seqs {
			seqByService[seq.ServiceID] = seq
		}

		svcMap := make(map[uuid.UUID]domain.Service, len(counter.ServiceIDs))
		svcRatio := make(map[uuid.UUID]int, len(counter.ServiceIDs))
		for _, svcID := range counter.ServiceIDs {
			svc, err := tx.GetServiceByID(ctx, svcID)
			if err != nil {
				return err
			}
			svcMap[svcID] = *svc
			svcRatio[svcID] = svc.PriorityRatioLimit
		}

		ticket, err := s.pickNextTicket(ctx, tx, branch.ID, queueDate, counter.ServiceIDs, seqByService, svcRatio)
		if err != nil {
			return err
		}
		serviceSnap = svcMap[ticket.ServiceID]

		if j, err := tx.FindJourneyByID(ctx, ticket.JourneyID); err == nil {
			trackingToken = j.TrackingToken
		}

		switch ticket.Priority {
		case domain.PriorityPriority:
			nextStreak := seqByService[ticket.ServiceID].PriorityStreak + 1
			if err := tx.UpdatePriorityStreak(ctx, branch.ID, ticket.ServiceID, queueDate, nextStreak); err != nil {
				return err
			}
		case domain.PriorityRegular:
			if err := tx.UpdatePriorityStreak(ctx, branch.ID, ticket.ServiceID, queueDate, 0); err != nil {
				return err
			}
		}

		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionCallNext)
		if err != nil {
			return err
		}

		cID := counter.ID
		ticket.CounterID = &cID
		ticket.Status = nextStatus
		ticket.RecallCount = 1
		ticket.CalledAt = &nowUTC
		ticket.LastCalledAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if err := tx.UpdateCounterCurrentTicket(ctx, counter.ID, &ticket.ID, nowUTC); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   branch.ID,
			EventType:  "TICKET_CALLED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  &cID,
			Metadata: map[string]any{
				"ticket_number": ticket.TicketNumber,
				"counter_code":  counter.Code,
				"recall_count":  ticket.RecallCount,
			},
			CreatedAt: nowUTC,
		}); err != nil {
			return err
		}

		claimed = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.publishTicketAction(ctx, domain.EventTicketCalled, claimed, branchCode, trackingToken, &counterSnap, &serviceSnap, map[string]any{
		"play_tts": true,
	})
	s.publishCounterDisplayActive(branchCode, counterSnap.Code, claimed, true)
	return claimed, nil
}

func (s *QueueService) pickNextTicket(
	ctx context.Context,
	tx domain.QueueTx,
	branchID uuid.UUID,
	queueDate time.Time,
	serviceIDs []uuid.UUID,
	seqByService map[uuid.UUID]domain.TicketSequence,
	svcRatio map[uuid.UUID]int,
) (*domain.Ticket, error) {
	// 1. EMERGENCY always comes first.
	emergencyCandidates := make([]domain.ServicePriorityCandidate, 0, len(serviceIDs))
	for _, svcID := range serviceIDs {
		emergencyCandidates = append(emergencyCandidates, domain.ServicePriorityCandidate{
			ServiceID: svcID,
			Priority:  domain.PriorityEmergency,
		})
	}
	if ticket, err := tx.ClaimNextWaitingTicket(ctx, branchID, queueDate, emergencyCandidates); err == nil {
		return ticket, nil
	} else if !isQueueEmptyErr(err) {
		return nil, err
	}

	// 2. Weighted Fair Queuing (preferred tier first, fallback tier second).
	preferred := make([]domain.ServicePriorityCandidate, 0, len(serviceIDs))
	fallback := make([]domain.ServicePriorityCandidate, 0, len(serviceIDs))
	for _, svcID := range serviceIDs {
		streak := seqByService[svcID].PriorityStreak
		limit := svcRatio[svcID]
		pref, fb := SelectPriorityOrder(streak, limit)
		preferred = append(preferred, domain.ServicePriorityCandidate{ServiceID: svcID, Priority: pref})
		fallback = append(fallback, domain.ServicePriorityCandidate{ServiceID: svcID, Priority: fb})
	}

	if ticket, err := tx.ClaimNextWaitingTicket(ctx, branchID, queueDate, preferred); err == nil {
		return ticket, nil
	} else if !isQueueEmptyErr(err) {
		return nil, err
	}

	return tx.ClaimNextWaitingTicket(ctx, branchID, queueDate, fallback)
}

func (s *QueueService) RecallTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionRecall)
		if err != nil {
			return err
		}

		branch, err := tx.GetBranchByID(ctx, ticket.BranchID)
		if err != nil {
			return err
		}
		if ticket.RecallCount >= branch.MaxRecall {
			return domain.ErrMaxRecallReached("maximum recall count reached", map[string]any{
				"recall_count": ticket.RecallCount,
				"max_recall":   branch.MaxRecall,
			})
		}
		if ticket.LastCalledAt != nil && branch.RecallCooldownSeconds > 0 {
			elapsed := nowUTC.Sub(*ticket.LastCalledAt)
			cooldown := time.Duration(branch.RecallCooldownSeconds) * time.Second
			if elapsed < cooldown {
				return domain.ErrRecallCooldown("recall cooldown is still active", map[string]any{
					"retry_after_seconds": int((cooldown - elapsed).Seconds()) + 1,
				})
			}
		}

		ticket.Status = nextStatus
		ticket.RecallCount++
		ticket.LastCalledAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_RECALLED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  ticket.CounterID,
			Metadata:   map[string]any{"recall_count": ticket.RecallCount},
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketRecalled, updated, map[string]any{"play_tts": true}, displayModeBlink)
	return updated, nil
}

func (s *QueueService) StartServing(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionStartServe)
		if err != nil {
			return err
		}

		ticket.Status = nextStatus
		ticket.ServingStartedAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_SERVING",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  ticket.CounterID,
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	if svc, svcErr := s.store.FindServiceByID(ctx, updated.ServiceID); svcErr == nil {
		metrics.ObserveTicketWait(updated.BranchID.String(), svc.Code, nowUTC.Sub(updated.CreatedAt).Seconds())
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketServing, updated, nil, displayModeSteady)
	return updated, nil
}

func (s *QueueService) HoldTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID, reason string) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionHold)
		if err != nil {
			return err
		}

		trimmedReason := strings.TrimSpace(reason)
		var reasonPtr *string
		if trimmedReason != "" {
			reasonPtr = &trimmedReason
		}

		prevCounterID := ticket.CounterID
		ticket.Status = nextStatus
		ticket.HoldReason = reasonPtr
		ticket.HeldAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if prevCounterID != nil {
			if err := tx.UpdateCounterCurrentTicket(ctx, *prevCounterID, nil, nowUTC); err != nil {
				return err
			}
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_HELD",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  prevCounterID,
			Metadata:   map[string]any{"hold_reason": trimmedReason},
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketHeld, updated, map[string]any{"hold_reason": updated.HoldReason}, displayModeIdle)
	return updated, nil
}

func (s *QueueService) ResumeTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID, counterID *uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		targetCounterID := counterID
		if targetCounterID == nil {
			// Non-locking read to discover its previous counter if caller omitted counter_id,
			// then lock counter BEFORE ticket to preserve consistent lock ordering.
			peekTicket, err := tx.FindTicketByID(ctx, ticketID)
			if err != nil {
				return err
			}
			if peekTicket.CounterID == nil {
				return domain.ErrValidation("counter_id is required to resume held ticket", map[string]any{"field": "counter_id"})
			}
			targetCounterID = peekTicket.CounterID
		}

		counter, err := tx.LockCounterForUpdate(ctx, *targetCounterID)
		if err != nil {
			return err
		}
		if err := ensureCounterOperator(actor, counter); err != nil {
			return err
		}
		if counter.Status != domain.CounterStatusOpen {
			return domain.ErrCounterNotOpen("counter must be OPEN to resume ticket", map[string]any{"status": counter.Status})
		}
		if counter.CurrentTicketID != nil {
			return domain.ErrCounterBusy("counter already holds an active ticket", map[string]any{"current_ticket_id": counter.CurrentTicketID})
		}

		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if ticket.BranchID != counter.BranchID {
			return domain.ErrForbidden("counter and ticket belong to different branches")
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionResume)
		if err != nil {
			return err
		}

		cID := counter.ID
		ticket.CounterID = &cID
		ticket.Status = nextStatus
		ticket.ResumedAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if err := tx.UpdateCounterCurrentTicket(ctx, counter.ID, &ticket.ID, nowUTC); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_SERVING",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  &cID,
			Metadata:   map[string]any{"resumed": true},
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketServing, updated, map[string]any{"resumed": true}, displayModeSteady)
	return updated, nil
}

func (s *QueueService) SkipTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket
	var prevStatus domain.TicketStatus

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionSkip)
		if err != nil {
			return err
		}

		prevCounterID := ticket.CounterID
		if fromStatus == domain.StatusHold {
			ticket.CounterID = nil
		}
		ticket.Status = nextStatus
		ticket.SkippedAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if prevCounterID != nil && fromStatus == domain.StatusCalled {
			if err := tx.UpdateCounterCurrentTicket(ctx, *prevCounterID, nil, nowUTC); err != nil {
				return err
			}
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_SKIPPED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  prevCounterID,
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		prevStatus = fromStatus
		return nil
	})
	if err != nil {
		return nil, err
	}
	mode := displayModeNone
	if prevStatus == domain.StatusCalled {
		mode = displayModeIdle
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketSkipped, updated, nil, mode)
	return updated, nil
}

func (s *QueueService) RequeueTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionRequeue)
		if err != nil {
			return err
		}

		branch, err := tx.GetBranchByID(ctx, ticket.BranchID)
		if err != nil {
			return err
		}
		_, todayQueueDate, err := BranchLocalDate(nowUTC, branch.Timezone)
		if err != nil {
			return err
		}

		if ticket.QueueDate.Format("2006-01-02") != todayQueueDate.Format("2006-01-02") {
			return domain.ErrRequeueWindowExpired("ticket belongs to a previous queue date", nil)
		}
		if ticket.SkippedAt != nil {
			grace := time.Duration(branch.RequeueGraceMinutes) * time.Minute
			if nowUTC.Sub(*ticket.SkippedAt) > grace {
				return domain.ErrRequeueWindowExpired("requeue grace window has expired", map[string]any{
					"requeue_grace_minutes": branch.RequeueGraceMinutes,
				})
			}
		}

		ticket.CounterID = nil
		ticket.Status = nextStatus
		ticket.RequeuedAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_REQUEUED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketRequeued, updated, nil, displayModeNone)
	return updated, nil
}

func (s *QueueService) CompleteTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, ticket); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionComplete)
		if err != nil {
			return err
		}

		dur := computeServiceDurationSeconds(ticket, nowUTC)
		ticket.Status = nextStatus
		ticket.CompletedAt = &nowUTC
		ticket.ServiceDurationSeconds = &dur
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if ticket.CounterID != nil {
			if err := tx.UpdateCounterCurrentTicket(ctx, *ticket.CounterID, nil, nowUTC); err != nil {
				return err
			}
		}

		if err := tx.UpdateJourneyStatus(ctx, ticket.JourneyID, domain.JourneyCompleted, &nowUTC); err != nil {
			return err
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_COMPLETED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  ticket.CounterID,
			Metadata:   map[string]any{"service_duration_seconds": dur},
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketCompleted, updated, map[string]any{"service_duration_seconds": updated.ServiceDurationSeconds}, displayModeIdle)
	return updated, nil
}

func (s *QueueService) TransferTicket(
	ctx context.Context,
	actor *domain.Actor,
	ticketID uuid.UUID,
	targetServiceID uuid.UUID,
	priority domain.TicketPriority,
) (*domain.TransferTicketResult, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if priority != "" && !priority.IsValid() {
		return nil, domain.ErrValidation("invalid priority", map[string]any{"field": "priority"})
	}

	nowUTC := s.now().UTC()
	var (
		oldTicketCopy domain.Ticket
		newTicketCopy domain.Ticket
		targetSvcCopy domain.Service
		trackingToken string
		queueDate     time.Time
		queuePosition int
	)

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		oldTicket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := s.ensureTicketOperator(ctx, actor, oldTicket); err != nil {
			return err
		}
		fromStatus := oldTicket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionTransfer)
		if err != nil {
			return err
		}
		if targetServiceID == oldTicket.ServiceID {
			return domain.ErrValidation("target_service_id must differ from current service", map[string]any{"field": "target_service_id"})
		}

		branch, err := tx.GetBranchByID(ctx, oldTicket.BranchID)
		if err != nil {
			return err
		}
		if !branch.IsActive {
			return domain.ErrBranchClosed("branch is currently inactive")
		}

		targetSvc, err := tx.GetServiceByID(ctx, targetServiceID)
		if err != nil {
			return err
		}
		if targetSvc.BranchID != oldTicket.BranchID {
			return domain.ErrValidation("target service belongs to another branch", map[string]any{"field": "target_service_id"})
		}
		if !targetSvc.IsActive {
			return domain.ErrServiceClosed("target service is currently inactive", map[string]any{"service_id": targetSvc.ID})
		}

		_, qDate, err := BranchLocalDate(nowUTC, branch.Timezone)
		if err != nil {
			return err
		}
		queueDate = qDate
		targetSvcCopy = *targetSvc

		journey, err := tx.FindJourneyByID(ctx, oldTicket.JourneyID)
		if err != nil {
			return err
		}
		trackingToken = journey.TrackingToken

		dur := computeServiceDurationSeconds(oldTicket, nowUTC)
		oldTicket.Status = nextStatus
		oldTicket.CompletedAt = &nowUTC
		oldTicket.ServiceDurationSeconds = &dur
		oldTicket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, oldTicket); err != nil {
			return err
		}
		oldTicketCopy = *oldTicket

		if oldTicket.CounterID != nil {
			if err := tx.UpdateCounterCurrentTicket(ctx, *oldTicket.CounterID, nil, nowUTC); err != nil {
				return err
			}
		}

		newPriority := priority
		if newPriority == "" {
			newPriority = oldTicket.Priority
		}

		seqNum, err := tx.NextSequenceAtomic(ctx, branch.ID, targetSvc.ID, queueDate)
		if err != nil {
			return err
		}

		fromID := oldTicket.ID
		newTicket := &domain.Ticket{
			ID:                      uuid.New(),
			BranchID:                branch.ID,
			JourneyID:               oldTicket.JourneyID,
			ServiceID:               targetSvc.ID,
			TransferredFromTicketID: &fromID,
			QueueDate:               queueDate,
			SequenceNumber:          seqNum,
			TicketNumber:            formatTicketNumber(targetSvc.Prefix, seqNum),
			Priority:                newPriority,
			Status:                  domain.StatusWaiting,
			CreatedAt:               nowUTC,
			UpdatedAt:               nowUTC,
		}
		if err := tx.CreateTicket(ctx, newTicket); err != nil {
			return err
		}
		newTicketCopy = *newTicket

		ahead, err := tx.CountWaitingAhead(ctx, newTicket)
		if err != nil {
			return err
		}
		queuePosition = ahead + 1

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   oldTicket.ID,
			BranchID:   branch.ID,
			EventType:  "TICKET_TRANSFERRED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  oldTicket.CounterID,
			Metadata: map[string]any{
				"new_ticket_id":     newTicket.ID.String(),
				"new_ticket_number": newTicket.TicketNumber,
				"target_service_id": targetSvc.ID.String(),
			},
			CreatedAt: nowUTC,
		}); err != nil {
			return err
		}

		return tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:  newTicket.ID,
			BranchID:  branch.ID,
			EventType: "TICKET_CREATED",
			ToStatus:  domain.StatusWaiting,
			ActorType: actorType,
			ActorID:   actorID,
			Metadata: map[string]any{
				"transferred_from_ticket_id": oldTicket.ID.String(),
				"ticket_number":              newTicket.TicketNumber,
			},
			CreatedAt: nowUTC,
		})
	})
	if err != nil {
		return nil, err
	}

	etaSeconds := 0
	if s.eta != nil {
		etaSeconds, err = s.eta.CalculateForPosition(ctx, oldTicketCopy.BranchID, targetSvcCopy, queueDate, queuePosition)
		if err != nil {
			return nil, err
		}
	}

	etaMinutes := secondsToMinutesCeil(etaSeconds)
	res := &domain.TransferTicketResult{
		OldTicket:     oldTicketCopy,
		NewTicket:     newTicketCopy,
		TargetService: targetSvcCopy,
		TrackingToken: trackingToken,
		QueuePosition: queuePosition,
		ETASeconds:    etaSeconds,
		ETAMinutes:    etaMinutes,
	}

	// Post-commit WS & IoT broadcasts
	s.publishAfterTicketMutation(ctx, domain.EventTicketTransferred, &oldTicketCopy, map[string]any{
		"old_ticket":     oldTicketCopy,
		"new_ticket":     newTicketCopy,
		"target_service": targetSvcCopy,
		"eta_seconds":    etaSeconds,
		"eta_minutes":    etaMinutes,
	}, displayModeIdle)

	waitingCount, _ := s.store.CountWaitingByService(ctx, oldTicketCopy.BranchID, targetSvcCopy.ID, queueDate)
	s.publishBranchEvent(ctx, oldTicketCopy.BranchID, []string{
		branchDisplayRoom(oldTicketCopy.BranchID),
		branchStaffRoom(oldTicketCopy.BranchID),
	}, domain.EventTicketCreated, map[string]any{
		"ticket_id":     newTicketCopy.ID,
		"ticket_number": newTicketCopy.TicketNumber,
		"service_id":    targetSvcCopy.ID,
		"service_code":  targetSvcCopy.Code,
		"service_name":  targetSvcCopy.Name,
		"priority":      newTicketCopy.Priority,
		"waiting_count": waitingCount,
		"ticket":        newTicketCopy,
	})

	return res, nil
}

func (s *QueueService) CancelTicket(ctx context.Context, actor *domain.Actor, ticketID uuid.UUID, reason string) (*domain.Ticket, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized("authentication required")
	}
	if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin {
		return nil, domain.ErrForbidden("only admins can cancel tickets")
	}

	nowUTC := s.now().UTC()
	var updated *domain.Ticket
	var prevStatus domain.TicketStatus

	err := s.store.WithTx(ctx, func(tx domain.QueueTx) error {
		ticket, err := tx.LockTicketForUpdate(ctx, ticketID)
		if err != nil {
			return err
		}
		if err := ensureBranchAccess(actor, ticket.BranchID); err != nil {
			return err
		}
		fromStatus := ticket.Status
		nextStatus, err := domain.ValidateTransition(fromStatus, domain.ActionCancel)
		if err != nil {
			return err
		}

		prevCounterID := ticket.CounterID
		if fromStatus == domain.StatusHold {
			ticket.CounterID = nil
		}
		ticket.Status = nextStatus
		ticket.CompletedAt = &nowUTC
		ticket.UpdatedAt = nowUTC
		if err := tx.UpdateTicket(ctx, ticket); err != nil {
			return err
		}

		if prevCounterID != nil && fromStatus == domain.StatusCalled {
			if err := tx.UpdateCounterCurrentTicket(ctx, *prevCounterID, nil, nowUTC); err != nil {
				return err
			}
		}

		activeCount, err := tx.CountActiveTicketsInJourney(ctx, ticket.JourneyID)
		if err != nil {
			return err
		}
		if activeCount == 0 {
			if err := tx.UpdateJourneyStatus(ctx, ticket.JourneyID, domain.JourneyCancelled, &nowUTC); err != nil {
				return err
			}
		}

		actorType, actorID := actorIdentity(actor)
		if err := tx.InsertTicketEvent(ctx, &domain.TicketEvent{
			TicketID:   ticket.ID,
			BranchID:   ticket.BranchID,
			EventType:  "TICKET_CANCELLED",
			FromStatus: &fromStatus,
			ToStatus:   nextStatus,
			ActorType:  actorType,
			ActorID:    actorID,
			CounterID:  prevCounterID,
			Metadata:   map[string]any{"reason": strings.TrimSpace(reason)},
			CreatedAt:  nowUTC,
		}); err != nil {
			return err
		}

		updated = ticket
		prevStatus = fromStatus
		return nil
	})
	if err != nil {
		return nil, err
	}
	mode := displayModeNone
	if prevStatus == domain.StatusCalled {
		mode = displayModeIdle
	}
	s.publishAfterTicketMutation(ctx, domain.EventTicketCancelled, updated, nil, mode)
	return updated, nil
}

func (s *QueueService) TrackJourney(ctx context.Context, trackingToken string) (*domain.JourneyTrackResult, error) {
	journey, err := s.store.FindJourneyByToken(ctx, strings.TrimSpace(trackingToken))
	if err != nil {
		return nil, err
	}

	branch, err := s.store.GetBranchByID(ctx, journey.BranchID)
	if err != nil {
		return nil, err
	}

	tickets, err := s.store.ListTicketsByJourney(ctx, journey.ID)
	if err != nil {
		return nil, err
	}

	services, err := s.store.ListServicesByBranch(ctx, branch.ID)
	if err != nil {
		return nil, err
	}
	svcMap := make(map[uuid.UUID]domain.Service, len(services))
	for _, svc := range services {
		svcMap[svc.ID] = svc
	}

	counterCache := make(map[uuid.UUID]*domain.Counter)
	stages := make([]domain.JourneyStage, 0, len(tickets))
	var activeStage *domain.JourneyStage

	for _, t := range tickets {
		svc := svcMap[t.ServiceID]
		stage := domain.JourneyStage{
			Ticket:      t,
			ServiceName: svc.Name,
			ServiceCode: svc.Code,
		}
		if t.CounterID != nil {
			c, ok := counterCache[*t.CounterID]
			if !ok {
				c, _ = s.store.FindCounterByID(ctx, *t.CounterID)
				counterCache[*t.CounterID] = c
			}
			if c != nil {
				code := c.Code
				name := c.Name
				stage.CounterCode = &code
				stage.CounterName = &name
			}
		}
		stages = append(stages, stage)
		if !domain.IsTerminalStatus(t.Status) {
			cp := stage
			activeStage = &cp
		}
	}

	queuePosition := 0
	etaSeconds := 0
	if activeStage != nil && activeStage.Ticket.Status == domain.StatusWaiting {
		ahead, err := s.store.CountWaitingAhead(ctx, &activeStage.Ticket)
		if err != nil {
			return nil, err
		}
		queuePosition = ahead + 1
		if s.eta != nil {
			if svc, ok := svcMap[activeStage.Ticket.ServiceID]; ok {
				etaSeconds, err = s.eta.CalculateForPosition(ctx, branch.ID, svc, activeStage.Ticket.QueueDate, queuePosition)
				if err != nil {
					return nil, err
				}
			}
		}
	}

	return &domain.JourneyTrackResult{
		Journey:       *journey,
		Branch:        *branch,
		ActiveStage:   activeStage,
		QueuePosition: queuePosition,
		ETASeconds:    etaSeconds,
		ETAMinutes:    secondsToMinutesCeil(etaSeconds),
		Stages:        stages,
	}, nil
}

func formatTicketNumber(prefix string, seq int) string {
	return fmt.Sprintf("%s-%03d", prefix, seq)
}

func computeServiceDurationSeconds(t *domain.Ticket, now time.Time) int {
	start := t.CreatedAt
	if t.ServingStartedAt != nil {
		start = *t.ServingStartedAt
	} else if t.CalledAt != nil {
		start = *t.CalledAt
	}
	dur := int(now.Sub(start).Seconds())
	if dur < 0 {
		return 0
	}
	return dur
}

func ensureCounterOperator(actor *domain.Actor, counter *domain.Counter) error {
	if err := ensureBranchAccess(actor, counter.BranchID); err != nil {
		return err
	}
	if actor.Role == domain.RoleCounterStaff {
		if counter.AssignedUserID != nil && (actor.UserID == nil || *counter.AssignedUserID != *actor.UserID) {
			return domain.ErrForbidden("counter is assigned to another staff member")
		}
	}
	return nil
}

func (s *QueueService) ensureTicketOperator(ctx context.Context, actor *domain.Actor, ticket *domain.Ticket) error {
	if err := ensureBranchAccess(actor, ticket.BranchID); err != nil {
		return err
	}
	switch actor.Role {
	case domain.RoleSuperAdmin, domain.RoleBranchAdmin, domain.RoleCounterStaff, domain.RoleIoTHardware:
	default:
		return domain.ErrForbidden("actor role is not permitted to operate on tickets")
	}
	if actor.Role == domain.RoleCounterStaff && ticket.CounterID != nil {
		counter, err := s.store.FindCounterByID(ctx, *ticket.CounterID)
		if err != nil {
			var appErr *domain.AppError
			if errors.As(err, &appErr) && appErr.Code == domain.ErrCodeNotFound {
				return nil
			}
			return err
		}
		if err := ensureCounterOperator(actor, counter); err != nil {
			return err
		}
	}
	return nil
}

func actorIdentity(actor *domain.Actor) (domain.ActorType, string) {
	if actor == nil {
		return domain.ActorSystem, "system"
	}
	if actor.IsDevice {
		id := actor.Username
		if actor.DeviceID != nil {
			id = actor.DeviceID.String()
		}
		if actor.Role == domain.RoleIoTHardware {
			return domain.ActorIoT, id
		}
		return domain.ActorKiosk, id
	}
	if actor.UserID != nil {
		return domain.ActorUser, actor.UserID.String()
	}
	return domain.ActorSystem, actor.Username
}

func isQueueEmptyErr(err error) bool {
	var appErr *domain.AppError
	return errors.As(err, &appErr) && appErr.Code == domain.ErrCodeQueueEmpty
}

type counterDisplayMode int

const (
	displayModeNone counterDisplayMode = iota
	displayModeBlink
	displayModeSteady
	displayModeIdle
)

func branchDisplayRoom(branchID uuid.UUID) string {
	return "branch:" + branchID.String() + ":display"
}

func branchStaffRoom(branchID uuid.UUID) string {
	return "branch:" + branchID.String() + ":staff"
}

func branchCounterRoom(branchID, counterID uuid.UUID) string {
	return "branch:" + branchID.String() + ":counter:" + counterID.String()
}

func (s *QueueService) publishBranchEvent(ctx context.Context, branchID uuid.UUID, rooms []string, eventType string, payload map[string]any) {
	if s.events == nil {
		return
	}
	_ = s.events.PublishBranchEvent(ctx, branchID, rooms, domain.EventEnvelope{
		EventID:   "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		Type:      eventType,
		BranchID:  branchID.String(),
		Timestamp: s.now(),
		Version:   1,
		Payload:   payload,
	})
}

func (s *QueueService) publishTicketAction(
	ctx context.Context,
	eventType string,
	ticket *domain.Ticket,
	branchCode string,
	trackingToken string,
	counter *domain.Counter,
	svc *domain.Service,
	extra map[string]any,
) {
	if s.events == nil || ticket == nil {
		return
	}

	payload := map[string]any{
		"ticket_id":     ticket.ID,
		"journey_id":    ticket.JourneyID,
		"ticket_number": ticket.TicketNumber,
		"priority":      ticket.Priority,
		"status":        ticket.Status,
		"recall_count":  ticket.RecallCount,
		"ticket":        ticket,
	}
	if svc != nil {
		payload["service"] = map[string]any{
			"id":     svc.ID,
			"code":   svc.Code,
			"name":   svc.Name,
			"prefix": svc.Prefix,
		}
	}
	if counter != nil {
		payload["counter"] = map[string]any{
			"id":   counter.ID,
			"code": counter.Code,
			"name": counter.Name,
		}
		payload["counter_id"] = counter.ID
	}
	for k, v := range extra {
		payload[k] = v
	}

	env := domain.EventEnvelope{
		EventID:   "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		Type:      eventType,
		BranchID:  ticket.BranchID.String(),
		Timestamp: s.now(),
		Version:   1,
		Payload:   payload,
	}

	rooms := []string{
		branchDisplayRoom(ticket.BranchID),
		branchStaffRoom(ticket.BranchID),
	}
	if counter != nil {
		rooms = append(rooms, branchCounterRoom(ticket.BranchID, counter.ID))
	}
	_ = s.events.PublishBranchEvent(ctx, ticket.BranchID, rooms, env)
	if trackingToken != "" {
		_ = s.events.PublishJourneyEvent(ctx, trackingToken, env)
	}
	_ = branchCode
}

func (s *QueueService) publishCounterDisplayActive(branchCode, counterCode string, ticket *domain.Ticket, blink bool) {
	if s.iot == nil || branchCode == "" || counterCode == "" || ticket == nil {
		return
	}
	_ = s.iot.PublishCounterDisplay(branchCode, counterCode, domain.CounterDisplayPayload{
		CounterCode:  counterCode,
		TicketNumber: ticket.TicketNumber,
		Status:       string(ticket.Status),
		Priority:     string(ticket.Priority),
		Blink:        blink,
		UpdatedAt:    s.now(),
	})
}

func (s *QueueService) publishCounterDisplayIdle(branchCode, counterCode string) {
	if s.iot == nil || branchCode == "" || counterCode == "" {
		return
	}
	_ = s.iot.PublishCounterDisplay(branchCode, counterCode, domain.CounterDisplayPayload{
		CounterCode:  counterCode,
		TicketNumber: "---",
		Status:       "IDLE",
		Blink:        false,
		UpdatedAt:    s.now(),
	})
}

func (s *QueueService) publishAfterTicketMutation(
	ctx context.Context,
	eventType string,
	ticket *domain.Ticket,
	extra map[string]any,
	mode counterDisplayMode,
) {
	if (s.events == nil && s.iot == nil) || ticket == nil {
		return
	}

	branch, err := s.store.GetBranchByID(ctx, ticket.BranchID)
	if err != nil {
		return
	}
	svc, _ := s.store.FindServiceByID(ctx, ticket.ServiceID)
	var counter *domain.Counter
	if ticket.CounterID != nil {
		counter, _ = s.store.FindCounterByID(ctx, *ticket.CounterID)
	}
	var trackingToken string
	if j, err := s.store.FindJourneyByID(ctx, ticket.JourneyID); err == nil {
		trackingToken = j.TrackingToken
	}

	s.publishTicketAction(ctx, eventType, ticket, branch.Code, trackingToken, counter, svc, extra)

	if counter != nil {
		switch mode {
		case displayModeBlink:
			s.publishCounterDisplayActive(branch.Code, counter.Code, ticket, true)
		case displayModeSteady:
			s.publishCounterDisplayActive(branch.Code, counter.Code, ticket, false)
		case displayModeIdle:
			s.publishCounterDisplayIdle(branch.Code, counter.Code)
		}
	}
}
