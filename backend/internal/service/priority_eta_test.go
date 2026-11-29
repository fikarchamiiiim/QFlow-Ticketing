package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
)

type stubETAQueueStore struct {
	domain.QueueStore
	metrics *domain.ETABaseMetrics
	calls   int
}

func (s *stubETAQueueStore) GetETABaseMetrics(_ context.Context, _, _ uuid.UUID, _ time.Time) (*domain.ETABaseMetrics, error) {
	s.calls++
	cp := *s.metrics
	return &cp, nil
}

type stubETACache struct {
	data map[string]domain.ETABaseMetrics
}

func newStubETACache() *stubETACache {
	return &stubETACache{data: make(map[string]domain.ETABaseMetrics)}
}

func (c *stubETACache) GetETAMetrics(_ context.Context, branchID, serviceID uuid.UUID, dateKey string) (*domain.ETABaseMetrics, error) {
	v, ok := c.data[branchID.String()+":"+serviceID.String()+":"+dateKey]
	if !ok {
		return nil, nil
	}
	cp := v
	return &cp, nil
}

func (c *stubETACache) SetETAMetrics(_ context.Context, branchID, serviceID uuid.UUID, dateKey string, metrics *domain.ETABaseMetrics, _ time.Duration) error {
	c.data[branchID.String()+":"+serviceID.String()+":"+dateKey] = *metrics
	return nil
}

func TestSelectPriorityOrder(t *testing.T) {
	tests := []struct {
		name         string
		streak       int
		limit        int
		wantPref     domain.TicketPriority
		wantFallback domain.TicketPriority
	}{
		{name: "streak 0 limit 2 -> PRIORITY", streak: 0, limit: 2, wantPref: domain.PriorityPriority, wantFallback: domain.PriorityRegular},
		{name: "streak 1 limit 2 -> PRIORITY", streak: 1, limit: 2, wantPref: domain.PriorityPriority, wantFallback: domain.PriorityRegular},
		{name: "streak 2 limit 2 -> REGULAR", streak: 2, limit: 2, wantPref: domain.PriorityRegular, wantFallback: domain.PriorityPriority},
		{name: "streak 5 limit 2 -> REGULAR", streak: 5, limit: 2, wantPref: domain.PriorityRegular, wantFallback: domain.PriorityPriority},
		{name: "limit 0 defaults to 2", streak: 1, limit: 0, wantPref: domain.PriorityPriority, wantFallback: domain.PriorityRegular},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pref, fb := SelectPriorityOrder(tc.streak, tc.limit)
			if pref != tc.wantPref || fb != tc.wantFallback {
				t.Fatalf("got (%s, %s), want (%s, %s)", pref, fb, tc.wantPref, tc.wantFallback)
			}
		})
	}
}

func TestIsServiceOpenAt(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	tests := []struct {
		name      string
		hour, min int
		open      string
		close     string
		want      bool
	}{
		{name: "at opening boundary", hour: 7, min: 0, open: "07:00:00", close: "17:00:00", want: true},
		{name: "midday open", hour: 12, min: 30, open: "07:00:00", close: "17:00:00", want: true},
		{name: "at closing boundary", hour: 17, min: 0, open: "07:00:00", close: "17:00:00", want: false},
		{name: "before opening", hour: 6, min: 59, open: "07:00:00", close: "17:00:00", want: false},
		{name: "24h operation same open/close", hour: 23, min: 59, open: "08:00:00", close: "08:00:00", want: true},
		{name: "24h operation midnight", hour: 0, min: 0, open: "00:00:00", close: "00:00:00", want: true},
		{name: "overnight open after start", hour: 23, min: 30, open: "22:00:00", close: "06:00:00", want: true},
		{name: "overnight open before end", hour: 5, min: 30, open: "22:00:00", close: "06:00:00", want: true},
		{name: "overnight closed midday", hour: 12, min: 0, open: "22:00:00", close: "06:00:00", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 11, 28, tc.hour, tc.min, 0, 0, loc)
			if got := IsServiceOpenAt(now, tc.open, tc.close); got != tc.want {
				t.Fatalf("IsServiceOpenAt = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGenerateTrackingToken(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for range 100 {
		tok, err := GenerateTrackingToken()
		if err != nil {
			t.Fatalf("GenerateTrackingToken failed: %v", err)
		}
		if len(tok) < 16 || len(tok) > 24 {
			t.Fatalf("expected 16..24 chars URL-safe token, got len=%d (%s)", len(tok), tok)
		}
		if _, dup := seen[tok]; dup {
			t.Fatalf("duplicate token generated: %s", tok)
		}
		seen[tok] = struct{}{}
	}
}

func TestETACalculator_CalculateForPosition(t *testing.T) {
	branchID := uuid.New()
	svc := domain.Service{
		ID:                uuid.New(),
		BranchID:          branchID,
		AvgServiceSeconds: 300,
	}
	qDate := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

	t.Run("fallback to service default when < 3 completed tickets and 0 active counters clamped to 1", func(t *testing.T) {
		store := &stubETAQueueStore{
			metrics: &domain.ETABaseMetrics{AvgDurationSeconds: 120, CompletedCount: 2, ActiveCounters: 0},
		}
		calc := NewETACalculator(store, nil)
		eta, err := calc.CalculateForPosition(context.Background(), branchID, svc, qDate, 3)
		if err != nil {
			t.Fatalf("CalculateForPosition failed: %v", err)
		}
		// ceil(3/1) * 300 = 900
		if eta != 900 {
			t.Fatalf("expected 900s, got %d", eta)
		}
	})

	t.Run("uses empirical average when >= 3 completed and caches in Redis", func(t *testing.T) {
		store := &stubETAQueueStore{
			metrics: &domain.ETABaseMetrics{AvgDurationSeconds: 180, CompletedCount: 5, ActiveCounters: 2},
		}
		cache := newStubETACache()
		calc := NewETACalculator(store, cache)

		eta1, err := calc.CalculateForPosition(context.Background(), branchID, svc, qDate, 5)
		if err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		// ceil(5/2) * 180 = 3 * 180 = 540
		if eta1 != 540 {
			t.Fatalf("expected 540s, got %d", eta1)
		}

		eta2, err := calc.CalculateForPosition(context.Background(), branchID, svc, qDate, 1)
		if err != nil {
			t.Fatalf("second call failed: %v", err)
		}
		if eta2 != 180 {
			t.Fatalf("expected 180s, got %d", eta2)
		}
		if store.calls != 1 {
			t.Fatalf("expected Redis cache hit on second call (store.calls=%d)", store.calls)
		}
	})
}
