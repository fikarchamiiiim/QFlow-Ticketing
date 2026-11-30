package ws_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	redisrepo "github.com/qflow/backend/internal/repository/redis"
	"github.com/qflow/backend/internal/ws"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func TestHub_Stress100ClientsAndSlowConsumerEviction(t *testing.T) {
	hub := ws.NewHub()
	branchID := uuid.New().String()
	room := ws.BranchDisplayRoom(branchID)

	const numClients = 100
	clients := make([]*ws.Client, 0, numClients)
	received := make([]atomic.Int64, numClients)

	var wg sync.WaitGroup
	var readersReady sync.WaitGroup
	readersReady.Add(numClients)
	var mu sync.Mutex

	// Connect 100 active fast clients concurrently, each with a reader goroutine draining its channel.
	for i := range numClients {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, ch := ws.NewTestClient(hub)
			hub.Register(c, []string{room})
			mu.Lock()
			clients = append(clients, c)
			mu.Unlock()
			go func() {
				readersReady.Done()
				for range ch {
					received[idx].Add(1)
				}
			}()
		}()
	}
	wg.Wait()
	readersReady.Wait()

	if got := hub.ActiveConnections(); got != numClients {
		t.Fatalf("expected %d active connections, got %d", numClients, got)
	}

	// Register one slow consumer that never reads and overflow its 128-message buffer.
	slowClient, _ := ws.NewTestClient(hub)
	hub.Register(slowClient, []string{room})

	// Broadcast more than SendChannelBuffer messages.
	for i := range ws.SendChannelBuffer + 10 {
		msg := []byte(fmt.Sprintf(`{"seq":%d}`, i))
		hub.BroadcastToRoom(room, msg)
	}

	// Only the slow consumer must have been evicted; all 100 active clients stay registered.
	if got := hub.ActiveConnections(); got != numClients {
		t.Fatalf("expected slow consumer to be evicted (active=%d, want=%d)", got, numClients)
	}

	// Verify fast clients received broadcasts
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if received[0].Load() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if received[0].Load() == 0 {
		t.Fatalf("expected fast client 0 to receive broadcasts")
	}

	// Concurrent unregister of all remaining clients under -race
	for _, c := range clients {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			hub.Unregister(c)
		}()
	}
	wg.Wait()

	if got := hub.ActiveConnections(); got != 0 {
		t.Fatalf("expected 0 active connections after unregister, got %d", got)
	}
}

func TestRedisBridge_TwoHubInstancesAndSingleUseTicket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	defer func() { _ = redisContainer.Terminate(ctx) }()

	addr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}
	rdb, err := redisrepo.NewClient(ctx, addr, "")
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	// 1. Test single-use WSTicketStore (GETDEL)
	ticketStore := redisrepo.NewWSTicketStore(rdb)
	branchID := uuid.New()
	err = ticketStore.Save(ctx, "tkt_single_use", domain.WSTicketPayload{
		Room:     ws.BranchDisplayRoom(branchID.String()),
		BranchID: &branchID,
		Role:     domain.RoleDisplayDevice,
	}, 30*time.Second)
	if err != nil {
		t.Fatalf("save ws ticket: %v", err)
	}
	gotPayload, err := ticketStore.Consume(ctx, "tkt_single_use")
	if err != nil || gotPayload.Room != ws.BranchDisplayRoom(branchID.String()) {
		t.Fatalf("consume first time failed: %+v err=%v", gotPayload, err)
	}
	if _, err := ticketStore.Consume(ctx, "tkt_single_use"); err == nil {
		t.Fatalf("expected second consume of single-use ws ticket to fail")
	}

	// 2. Test cross-instance Redis Pub/Sub between Hub A and Hub B (<150ms propagation)
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	hubA := ws.NewHub()
	hubB := ws.NewHub()
	bridgeA := ws.NewRedisBridge(rdb, hubA, logger)
	bridgeB := ws.NewRedisBridge(rdb, hubB, logger)

	closeA, err := bridgeA.Start(ctx)
	if err != nil {
		t.Fatalf("start bridgeA: %v", err)
	}
	defer func() { _ = closeA() }()

	closeB, err := bridgeB.Start(ctx)
	if err != nil {
		t.Fatalf("start bridgeB: %v", err)
	}
	defer func() { _ = closeB() }()

	room := ws.BranchDisplayRoom(branchID.String())
	clientOnB, chB := ws.NewTestClient(hubB)
	hubB.Register(clientOnB, []string{room})
	defer hubB.Unregister(clientOnB)

	sentAt := time.Now()
	err = bridgeA.PublishBranchEvent(ctx, branchID, []string{room}, domain.EventEnvelope{
		EventID:   "evt_cross_instance",
		Type:      domain.EventTicketCalled,
		BranchID:  branchID.String(),
		Timestamp: sentAt,
		Version:   1,
		Payload:   map[string]any{"ticket_number": "B-015"},
	})
	if err != nil {
		t.Fatalf("publish from bridgeA: %v", err)
	}

	select {
	case raw := <-chB:
		latency := time.Since(sentAt)
		if latency > 150*time.Millisecond {
			t.Fatalf("cross-instance propagation took %v (> 150ms SLO)", latency)
		}
		var env domain.EventEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("unmarshal received envelope: %v", err)
		}
		if env.EventID != "evt_cross_instance" || env.Type != domain.EventTicketCalled {
			t.Fatalf("unexpected envelope: %+v", env)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for cross-instance event on Hub B")
	}
}
