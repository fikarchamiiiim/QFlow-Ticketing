package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

// SnapshotService builds consistent state snapshots for TV Display, Staff Workstation, and QR Tracker.
type SnapshotService struct {
	store domain.QueueStore
	eta   *ETACalculator
}

func NewSnapshotService(store domain.QueueStore, eta *ETACalculator) *SnapshotService {
	return &SnapshotService{
		store: store,
		eta:   eta,
	}
}

func (s *SnapshotService) GetDisplaySnapshotByBranchCode(ctx context.Context, branchCode string, includeStaffQueues bool) (*domain.DisplaySnapshot, error) {
	branch, err := s.store.GetBranchByCode(ctx, strings.ToUpper(strings.TrimSpace(branchCode)))
	if err != nil {
		return nil, err
	}
	return s.buildSnapshot(ctx, branch, includeStaffQueues)
}

func (s *SnapshotService) GetDisplaySnapshotByBranchID(ctx context.Context, branchID uuid.UUID, includeStaffQueues bool) (*domain.DisplaySnapshot, error) {
	branch, err := s.store.GetBranchByID(ctx, branchID)
	if err != nil {
		return nil, err
	}
	return s.buildSnapshot(ctx, branch, includeStaffQueues)
}

func (s *SnapshotService) buildSnapshot(ctx context.Context, branch *domain.Branch, includeStaffQueues bool) (*domain.DisplaySnapshot, error) {
	_, queueDate, err := BranchLocalDate(time.Now().UTC(), branch.Timezone)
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

	counters, err := s.store.ListCountersByBranch(ctx, branch.ID)
	if err != nil {
		return nil, err
	}
	counterMap := make(map[uuid.UUID]domain.Counter, len(counters))
	for _, c := range counters {
		counterMap[c.ID] = c
	}

	tickets, err := s.store.ListTicketsByBranchAndDate(ctx, branch.ID, queueDate)
	if err != nil {
		return nil, err
	}

	ticketMap := make(map[uuid.UUID]domain.Ticket, len(tickets))
	waitingCountBySvc := make(map[uuid.UUID]int, len(services))
	var (
		recentCandidates []domain.Ticket
		waitingTickets   []domain.Ticket
		heldTickets      []domain.Ticket
		skippedTickets   []domain.Ticket
	)

	for _, t := range tickets {
		ticketMap[t.ID] = t
		switch t.Status {
		case domain.StatusWaiting:
			waitingCountBySvc[t.ServiceID]++
			if includeStaffQueues {
				waitingTickets = append(waitingTickets, t)
			}
		case domain.StatusHold:
			if includeStaffQueues {
				heldTickets = append(heldTickets, t)
			}
		case domain.StatusSkipped:
			if includeStaffQueues {
				skippedTickets = append(skippedTickets, t)
			}
		}
		if t.CalledAt != nil && t.CounterID != nil && (t.Status == domain.StatusCalled || t.Status == domain.StatusServing) {
			recentCandidates = append(recentCandidates, t)
		}
	}

	counterSnapshots := make([]domain.CounterSnapshot, 0, len(counters))
	for _, c := range counters {
		snap := domain.CounterSnapshot{Counter: c}
		if c.CurrentTicketID != nil {
			if t, ok := ticketMap[*c.CurrentTicketID]; ok {
				cp := t
				snap.CurrentTicket = &cp
				if svc, ok := svcMap[t.ServiceID]; ok {
					snap.ServiceCode = svc.Code
					snap.ServiceName = svc.Name
				}
			}
		}
		counterSnapshots = append(counterSnapshots, snap)
	}

	waitingSummaries := make([]domain.ServiceWaitingSummary, 0, len(services))
	for _, svc := range services {
		waiting := waitingCountBySvc[svc.ID]
		etaSeconds := 0
		if s.eta != nil {
			etaSeconds, err = s.eta.CalculateForPosition(ctx, branch.ID, svc, queueDate, waiting+1)
			if err != nil {
				return nil, err
			}
		}
		waitingSummaries = append(waitingSummaries, domain.ServiceWaitingSummary{
			ServiceID:    svc.ID,
			ServiceCode:  svc.Code,
			ServiceName:  svc.Name,
			Prefix:       svc.Prefix,
			WaitingCount: waiting,
			ETASeconds:   etaSeconds,
			ETAMinutes:   secondsToMinutesCeil(etaSeconds),
		})
	}

	sort.Slice(recentCandidates, func(i, j int) bool {
		ti := recentCandidates[i].CalledAt
		tj := recentCandidates[j].CalledAt
		if recentCandidates[i].LastCalledAt != nil {
			ti = recentCandidates[i].LastCalledAt
		}
		if recentCandidates[j].LastCalledAt != nil {
			tj = recentCandidates[j].LastCalledAt
		}
		return ti.After(*tj)
	})

	limit := min(len(recentCandidates), 5)
	recentCalls := make([]domain.RecentCallItem, 0, limit)
	for i := range limit {
		t := recentCandidates[i]
		c := counterMap[*t.CounterID]
		svc := svcMap[t.ServiceID]
		calledAt := *t.CalledAt
		if t.LastCalledAt != nil {
			calledAt = *t.LastCalledAt
		}
		recentCalls = append(recentCalls, domain.RecentCallItem{
			TicketID:     t.ID,
			TicketNumber: t.TicketNumber,
			Priority:     t.Priority,
			Status:       t.Status,
			CounterID:    c.ID,
			CounterCode:  c.Code,
			CounterName:  c.Name,
			ServiceName:  svc.Name,
			CalledAt:     calledAt,
		})
	}

	return &domain.DisplaySnapshot{
		Branch:                 *branch,
		Counters:               counterSnapshots,
		WaitingCountsByService: waitingSummaries,
		RecentCalls:            recentCalls,
		WaitingTickets:         waitingTickets,
		HeldTickets:            heldTickets,
		SkippedTickets:         skippedTickets,
	}, nil
}

// GetJourneySnapshot builds the initial SNAPSHOT_SYNC payload for a visitor QR tracker connection.
func (s *SnapshotService) GetJourneySnapshot(ctx context.Context, trackingToken string) (*domain.JourneyTrackResult, error) {
	return NewQueueService(s.store, s.eta).TrackJourney(ctx, trackingToken)
}
