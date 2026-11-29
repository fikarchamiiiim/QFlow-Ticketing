package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

const etaCacheTTL = 10 * time.Second

// ETACalculator computes dynamic waiting time estimates per service using recent completions and active counters.
type ETACalculator struct {
	store domain.QueueStore
	cache domain.ETACacheStore
}

func NewETACalculator(store domain.QueueStore, cache domain.ETACacheStore) *ETACalculator {
	return &ETACalculator{
		store: store,
		cache: cache,
	}
}

// CalculateForPosition returns estimated wait time in seconds for queue position P (1-based).
func (e *ETACalculator) CalculateForPosition(
	ctx context.Context,
	branchID uuid.UUID,
	svc domain.Service,
	queueDate time.Time,
	position int,
) (int, error) {
	if position <= 0 {
		return 0, nil
	}

	metrics, err := e.getMetrics(ctx, branchID, svc.ID, queueDate)
	if err != nil {
		return 0, err
	}

	avgDuration := svc.AvgServiceSeconds
	if metrics != nil && metrics.CompletedCount >= 3 && metrics.AvgDurationSeconds > 0 {
		avgDuration = metrics.AvgDurationSeconds
	}
	if avgDuration <= 0 {
		avgDuration = 300
	}

	activeCounters := 1
	if metrics != nil && metrics.ActiveCounters > 1 {
		activeCounters = metrics.ActiveCounters
	}

	batches := int(math.Ceil(float64(position) / float64(activeCounters)))
	return batches * avgDuration, nil
}

func (e *ETACalculator) getMetrics(ctx context.Context, branchID, serviceID uuid.UUID, queueDate time.Time) (*domain.ETABaseMetrics, error) {
	dateKey := queueDate.Format("2006-01-02")
	if e.cache != nil {
		cached, err := e.cache.GetETAMetrics(ctx, branchID, serviceID, dateKey)
		if err == nil && cached != nil {
			return cached, nil
		}
	}

	metrics, err := e.store.GetETABaseMetrics(ctx, branchID, serviceID, queueDate)
	if err != nil {
		return nil, err
	}

	if e.cache != nil && metrics != nil {
		_ = e.cache.SetETAMetrics(ctx, branchID, serviceID, dateKey, metrics, etaCacheTTL)
	}
	return metrics, nil
}

func secondsToMinutesCeil(seconds int) int {
	if seconds <= 0 {
		return 0
	}
	return int(math.Ceil(float64(seconds) / 60.0))
}
