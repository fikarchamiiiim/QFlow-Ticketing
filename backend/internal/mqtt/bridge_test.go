package mqtt_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	qmqtt "github.com/qflow/backend/internal/mqtt"
	redisrepo "github.com/qflow/backend/internal/repository/redis"
	"github.com/qflow/backend/internal/service"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
)

type stubMQTTQueueStore struct {
	domain.QueueStore
	mu             sync.Mutex
	branch         domain.Branch
	counter        domain.Counter
	svc            domain.Service
	ticket         domain.Ticket
	callNextCount  int
	waitingClaimed bool
}

func (s *stubMQTTQueueStore) WithTx(_ context.Context, fn func(tx domain.QueueTx) error) error {
	return fn(&stubMQTTQueueTx{s: s})
}

func (s *stubMQTTQueueStore) GetBranchByCode(_ context.Context, _ string) (*domain.Branch, error) {
	cp := s.branch
	return &cp, nil
}

func (s *stubMQTTQueueStore) GetBranchByID(_ context.Context, _ uuid.UUID) (*domain.Branch, error) {
	cp := s.branch
	return &cp, nil
}

func (s *stubMQTTQueueStore) FindServiceByID(_ context.Context, _ uuid.UUID) (*domain.Service, error) {
	cp := s.svc
	return &cp, nil
}

func (s *stubMQTTQueueStore) FindCounterByID(_ context.Context, _ uuid.UUID) (*domain.Counter, error) {
	cp := s.counter
	return &cp, nil
}

func (s *stubMQTTQueueStore) ListCountersByBranch(_ context.Context, _ uuid.UUID) ([]domain.Counter, error) {
	return []domain.Counter{s.counter}, nil
}

func (s *stubMQTTQueueStore) FindJourneyByID(_ context.Context, _ uuid.UUID) (*domain.TicketJourney, error) {
	return &domain.TicketJourney{ID: s.ticket.JourneyID, TrackingToken: "tok_test_1234567890"}, nil
}
func (s *stubMQTTQueueStore) CountWaitingByBranch(_ context.Context, _ uuid.UUID, _ time.Time) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}

type stubMQTTQueueTx struct {
	s *stubMQTTQueueStore
}

func (t *stubMQTTQueueTx) GetBranchByID(_ context.Context, _ uuid.UUID) (*domain.Branch, error) {
	cp := t.s.branch
	return &cp, nil
}
func (t *stubMQTTQueueTx) GetBranchByCode(_ context.Context, _ string) (*domain.Branch, error) {
	cp := t.s.branch
	return &cp, nil
}
func (t *stubMQTTQueueTx) GetServiceByID(_ context.Context, _ uuid.UUID) (*domain.Service, error) {
	cp := t.s.svc
	return &cp, nil
}
func (t *stubMQTTQueueTx) LockCounterForUpdate(_ context.Context, _ uuid.UUID) (*domain.Counter, error) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := t.s.counter
	return &cp, nil
}
func (t *stubMQTTQueueTx) UpdateCounterCurrentTicket(_ context.Context, _ uuid.UUID, ticketID *uuid.UUID, _ time.Time) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.s.counter.CurrentTicketID = ticketID
	return nil
}
func (t *stubMQTTQueueTx) NextSequenceAtomic(_ context.Context, _, _ uuid.UUID, _ time.Time) (int, error) {
	return 1, nil
}
func (t *stubMQTTQueueTx) LockSequencesForUpdate(_ context.Context, _ uuid.UUID, _ []uuid.UUID, _ time.Time) ([]domain.TicketSequence, error) {
	return []domain.TicketSequence{{BranchID: t.s.branch.ID, ServiceID: t.s.svc.ID, LastNumber: 1}}, nil
}
func (t *stubMQTTQueueTx) UpdatePriorityStreak(_ context.Context, _, _ uuid.UUID, _ time.Time, _ int) error {
	return nil
}
func (t *stubMQTTQueueTx) CreateJourney(_ context.Context, _ *domain.TicketJourney) error { return nil }
func (t *stubMQTTQueueTx) FindJourneyByID(_ context.Context, _ uuid.UUID) (*domain.TicketJourney, error) {
	return &domain.TicketJourney{ID: t.s.ticket.JourneyID, TrackingToken: "tok_test_1234567890"}, nil
}
func (t *stubMQTTQueueTx) UpdateJourneyStatus(_ context.Context, _ uuid.UUID, _ domain.JourneyStatus, _ *time.Time) error {
	return nil
}
func (t *stubMQTTQueueTx) CreateTicket(_ context.Context, _ *domain.Ticket) error { return nil }
func (t *stubMQTTQueueTx) FindTicketByID(_ context.Context, _ uuid.UUID) (*domain.Ticket, error) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := t.s.ticket
	return &cp, nil
}
func (t *stubMQTTQueueTx) LockTicketForUpdate(_ context.Context, _ uuid.UUID) (*domain.Ticket, error) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	cp := t.s.ticket
	return &cp, nil
}
func (t *stubMQTTQueueTx) UpdateTicket(_ context.Context, ticket *domain.Ticket) error {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.s.ticket = *ticket
	return nil
}
func (t *stubMQTTQueueTx) ClaimNextWaitingTicket(_ context.Context, _ uuid.UUID, _ time.Time, candidates []domain.ServicePriorityCandidate) (*domain.Ticket, error) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.s.waitingClaimed {
		return nil, domain.ErrQueueEmpty("empty")
	}
	for _, c := range candidates {
		if c.ServiceID == t.s.svc.ID && c.Priority == t.s.ticket.Priority {
			t.s.waitingClaimed = true
			t.s.callNextCount++
			cp := t.s.ticket
			return &cp, nil
		}
	}
	return nil, domain.ErrQueueEmpty("empty")
}
func (t *stubMQTTQueueTx) CountActiveTicketsInJourney(_ context.Context, _ uuid.UUID) (int, error) {
	return 1, nil
}
func (t *stubMQTTQueueTx) CountWaitingAhead(_ context.Context, _ *domain.Ticket) (int, error) {
	return 0, nil
}
func (t *stubMQTTQueueTx) InsertTicketEvent(_ context.Context, _ *domain.TicketEvent) error {
	return nil
}

type stubMQTTDeviceRepo struct {
	mu       sync.Mutex
	statuses map[string]domain.DeviceStatus
}

func (r *stubMQTTDeviceRepo) ListByBranch(_ context.Context, _ uuid.UUID) ([]domain.IoTDevice, error) {
	return nil, nil
}
func (r *stubMQTTDeviceRepo) FindByID(_ context.Context, _ uuid.UUID) (*domain.IoTDevice, error) {
	return nil, domain.ErrNotFound("not found")
}
func (r *stubMQTTDeviceRepo) FindByUID(_ context.Context, _ string) (*domain.IoTDevice, error) {
	return nil, domain.ErrNotFound("not found")
}
func (r *stubMQTTDeviceRepo) Create(_ context.Context, _ *domain.IoTDevice) error { return nil }
func (r *stubMQTTDeviceRepo) UpdateSecretHash(_ context.Context, _ uuid.UUID, _ string, _ time.Time) error {
	return nil
}
func (r *stubMQTTDeviceRepo) UpdatePresence(_ context.Context, uid string, status domain.DeviceStatus, _ time.Time, _ *string, _ map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses[uid] = status
	return nil
}
func (r *stubMQTTDeviceRepo) UpsertByUID(_ context.Context, _ *domain.IoTDevice) error { return nil }

type stubMQTTEventPub struct {
	mu     sync.Mutex
	events []domain.EventEnvelope
}

func (p *stubMQTTEventPub) PublishBranchEvent(_ context.Context, _ uuid.UUID, _ []string, event domain.EventEnvelope) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, event)
	return nil
}

func (p *stubMQTTEventPub) PublishJourneyEvent(_ context.Context, _ string, _ domain.EventEnvelope) error {
	return nil
}

func TestMQTTBridge_DedupRetainedAndLWT(t *testing.T) {
	ctx := context.Background()

	confAbs, err := filepath.Abs(filepath.Join("..", "..", "..", "deploy", "mosquitto", "mosquitto.conf"))
	if err != nil {
		t.Fatalf("resolve mosquitto.conf: %v", err)
	}

	mosqContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "eclipse-mosquitto:2",
			ExposedPorts: []string{"1883/tcp"},
			Files: []testcontainers.ContainerFile{
				{
					HostFilePath:      confAbs,
					ContainerFilePath: "/mosquitto/config/mosquitto.conf",
					FileMode:          0o644,
				},
			},
			WaitingFor: wait.ForListeningPort("1883/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start mosquitto container: %v", err)
	}
	defer func() { _ = mosqContainer.Terminate(ctx) }()

	brokerEndpoint, err := mosqContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("mosquitto endpoint: %v", err)
	}
	brokerURL := "tcp://" + brokerEndpoint

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	defer func() { _ = redisContainer.Terminate(ctx) }()

	redisAddr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}
	rdb, err := redisrepo.NewClient(ctx, redisAddr, "")
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	branchID := uuid.New()
	svcID := uuid.New()
	counterID := uuid.New()
	ticketID := uuid.New()

	store := &stubMQTTQueueStore{
		branch: domain.Branch{ID: branchID, Code: "RS-MQTT", Timezone: "Asia/Jakarta", IsActive: true, MaxRecall: 3},
		svc:    domain.Service{ID: svcID, BranchID: branchID, Code: "POLI", Prefix: "B", PriorityRatioLimit: 2, IsActive: true},
		counter: domain.Counter{
			ID:         counterID,
			BranchID:   branchID,
			Code:       "C1",
			Name:       "Loket 1",
			Status:     domain.CounterStatusOpen,
			ServiceIDs: []uuid.UUID{svcID},
		},
		ticket: domain.Ticket{
			ID:           ticketID,
			BranchID:     branchID,
			JourneyID:    uuid.New(),
			ServiceID:    svcID,
			TicketNumber: "B-001",
			Priority:     domain.PriorityRegular,
			Status:       domain.StatusWaiting,
			CreatedAt:    time.Now().UTC(),
		},
	}

	dedup := redisrepo.NewIoTDedupStore(rdb)
	devRepo := &stubMQTTDeviceRepo{statuses: make(map[string]domain.DeviceStatus)}
	eventPub := &stubMQTTEventPub{}
	queueSvc := service.NewQueueService(store, nil)

	bridge, err := qmqtt.NewBridge(qmqtt.BridgeConfig{
		BrokerURL: brokerURL,
		ClientID:  "qflow-test-bridge",
	}, queueSvc, store, devRepo, dedup, eventPub, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err != nil {
		t.Fatalf("NewBridge failed: %v", err)
	}
	defer bridge.Close()
	queueSvc.SetPublishers(eventPub, bridge)

	// 1. Test button deduplication + retained counter display
	pubOpts := pahomqtt.NewClientOptions().AddBroker(brokerURL).SetClientID("sim-btn-01")
	pubClient := pahomqtt.NewClient(pubOpts)
	if tok := pubClient.Connect(); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("pubClient connect: %v", tok.Error())
	}
	defer pubClient.Disconnect(200)

	cmdPayload, _ := json.Marshal(map[string]any{
		"device_uid": "esp32-c1-01",
		"event_id":   "btn-001",
		"action":     "CALL_NEXT",
	})
	for range 2 {
		tok := pubClient.Publish(qmqtt.CounterCommandTopic("RS-MQTT", "C1"), 1, false, cmdPayload)
		tok.WaitTimeout(3 * time.Second)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		store.mu.Lock()
		cnt := store.callNextCount
		store.mu.Unlock()
		if cnt == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Allow extra 200ms to confirm duplicate did NOT increment count to 2
	time.Sleep(200 * time.Millisecond)
	store.mu.Lock()
	if store.callNextCount != 1 {
		store.mu.Unlock()
		t.Fatalf("expected deduplicated CallNext count=1, got %d", store.callNextCount)
	}
	store.mu.Unlock()

	// New subscriber should receive retained display message B-001
	retainedCh := make(chan domain.CounterDisplayPayload, 1)
	lateOpts := pahomqtt.NewClientOptions().AddBroker(brokerURL).SetClientID("late-oled-c1")
	lateClient := pahomqtt.NewClient(lateOpts)
	if tok := lateClient.Connect(); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("lateClient connect: %v", tok.Error())
	}
	defer lateClient.Disconnect(200)
	if tok := lateClient.Subscribe(qmqtt.CounterDisplayTopic("RS-MQTT", "C1"), 1, func(_ pahomqtt.Client, m pahomqtt.Message) {
		var dp domain.CounterDisplayPayload
		if err := json.Unmarshal(m.Payload(), &dp); err == nil {
			select {
			case retainedCh <- dp:
			default:
			}
		}
	}); !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
		t.Fatalf("late subscribe failed: %v", tok.Error())
	}

	select {
	case dp := <-retainedCh:
		if dp.TicketNumber != "B-001" {
			t.Fatalf("expected retained ticket B-001, got %+v", dp)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for retained display payload")
	}

	// 2. Test LWT OFFLINE when device drops TCP ungracefully
	lwtTopic := qmqtt.DeviceStatusTopic("RS-MQTT", "esp32-lwt-test")
	lwtClientID := "esp32-lwt-test"
	conn, err := net.DialTimeout("tcp", brokerEndpoint, 3*time.Second)
	if err != nil {
		t.Fatalf("raw dial mosquitto for LWT: %v", err)
	}
	lwtOpts := pahomqtt.NewClientOptions().
		SetCustomOpenConnectionFn(func(_ *url.URL, _ pahomqtt.ClientOptions) (net.Conn, error) {
			return conn, nil
		}).
		AddBroker(brokerURL).
		SetClientID(lwtClientID).
		SetKeepAlive(2*time.Second).
		SetWill(lwtTopic, "OFFLINE", 1, true)
	lwtClient := pahomqtt.NewClient(lwtOpts)
	if tok := lwtClient.Connect(); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("lwtClient connect: %v", tok.Error())
	}
	lwtClient.Publish(lwtTopic, 1, true, "ONLINE").WaitTimeout(3 * time.Second)

	// Force ungraceful TCP close (bypassing MQTT DISCONNECT packet)
	_ = conn.Close()

	lwtDeadline := time.Now().Add(6 * time.Second)
	var gotOffline bool
	for time.Now().Before(lwtDeadline) {
		devRepo.mu.Lock()
		st := devRepo.statuses["esp32-lwt-test"]
		devRepo.mu.Unlock()
		if st == domain.DeviceOffline {
			gotOffline = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !gotOffline {
		t.Fatalf("expected LWT to update device status to OFFLINE")
	}
}
