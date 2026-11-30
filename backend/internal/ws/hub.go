package ws

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/qflow/backend/internal/metrics"
)

const (
	ReadBufferSize    = 1024
	WriteBufferSize   = 1024
	MaxMessageSize    = 4096
	WriteWait         = 10 * time.Second
	PongWait          = 60 * time.Second
	PingPeriod        = 54 * time.Second
	SendChannelBuffer = 128
)

// Room helpers following the canonical QFlow room naming convention.
func BranchDisplayRoom(branchID string) string { return "branch:" + branchID + ":display" }
func BranchStaffRoom(branchID string) string   { return "branch:" + branchID + ":staff" }
func BranchCounterRoom(branchID, counterID string) string {
	return "branch:" + branchID + ":counter:" + counterID
}
func JourneyRoom(trackingToken string) string { return "journey:" + trackingToken }

// NewUpgrader returns a configured Gorilla WebSocket upgrader.
func NewUpgrader(checkOrigin func(r *http.Request) bool) websocket.Upgrader {
	if checkOrigin == nil {
		checkOrigin = func(_ *http.Request) bool { return true }
	}
	return websocket.Upgrader{
		ReadBufferSize:  ReadBufferSize,
		WriteBufferSize: WriteBufferSize,
		CheckOrigin:     checkOrigin,
	}
}

// Hub manages WebSocket rooms and client fan-out without data races or blocking slow consumers.
type Hub struct {
	mu      sync.RWMutex
	rooms   map[string]map[*Client]struct{}
	clients map[*Client][]string
}

func NewHub() *Hub {
	return &Hub{
		rooms:   make(map[string]map[*Client]struct{}),
		clients: make(map[*Client][]string),
	}
}

// Register adds a client to one or more rooms.
func (h *Hub) Register(client *Client, roomNames []string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	copiedRooms := make([]string, 0, len(roomNames))
	for _, room := range roomNames {
		if room == "" {
			continue
		}
		if h.rooms[room] == nil {
			h.rooms[room] = make(map[*Client]struct{})
		}
		h.rooms[room][client] = struct{}{}
		copiedRooms = append(copiedRooms, room)
	}
	h.clients[client] = copiedRooms
	metrics.IncWSConnection(extractBranchIDFromRooms(copiedRooms))
}

// Unregister removes a client from all rooms and closes its send channel once.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	rooms, exists := h.clients[client]
	if exists {
		for _, room := range rooms {
			if set, ok := h.rooms[room]; ok {
				delete(set, client)
				if len(set) == 0 {
					delete(h.rooms, room)
				}
			}
		}
		delete(h.clients, client)
		metrics.DecWSConnection(extractBranchIDFromRooms(rooms))
	}
	h.mu.Unlock()

	if exists {
		client.closeSend()
	}
}

// BroadcastToRoom sends a payload to all clients in a room, evicting slow consumers whose buffers are full.
func (h *Hub) BroadcastToRoom(room string, payload []byte) {
	h.mu.RLock()
	set := h.rooms[room]
	if len(set) == 0 {
		h.mu.RUnlock()
		return
	}
	targets := make([]*Client, 0, len(set))
	for c := range set {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	var slowClients []*Client
	for _, c := range targets {
		if !c.trySend(payload) {
			slowClients = append(slowClients, c)
		}
	}

	for _, c := range slowClients {
		h.Unregister(c)
	}
}

// SendToClient delivers an initial message (such as SNAPSHOT_SYNC) directly to a single client.
func (h *Hub) SendToClient(client *Client, payload []byte) bool {
	if !client.trySend(payload) {
		h.Unregister(client)
		return false
	}
	return true
}

// ActiveConnections returns the number of currently registered clients.
func (h *Hub) ActiveConnections() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Shutdown sends a close frame and closes every connected WebSocket client cleanly.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	all := make([]*Client, 0, len(h.clients))
	for c, rooms := range h.clients {
		all = append(all, c)
		metrics.DecWSConnection(extractBranchIDFromRooms(rooms))
	}
	h.rooms = make(map[string]map[*Client]struct{})
	h.clients = make(map[*Client][]string)
	h.mu.Unlock()

	for _, c := range all {
		c.closeSend()
	}
	var wg sync.WaitGroup
	for _, c := range all {
		wg.Add(1)
		go func(cl *Client) {
			defer wg.Done()
			cl.waitPumps(2 * time.Second)
		}(c)
	}
	wg.Wait()
}

func extractBranchIDFromRooms(rooms []string) string {
	for _, r := range rooms {
		if strings.HasPrefix(r, "branch:") {
			parts := strings.Split(r, ":")
			if len(parts) >= 2 && parts[1] != "" {
				return parts[1]
			}
		}
	}
	return "journey"
}
