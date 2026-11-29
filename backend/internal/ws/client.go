package ws

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Client wraps a single Gorilla WebSocket connection with buffered outbound delivery.
type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	send      chan []byte
	closeOnce sync.Once
	closed    atomic.Bool
	wg        sync.WaitGroup
}

func NewClient(hub *Hub, conn *websocket.Conn) *Client {
	return &Client{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, SendChannelBuffer),
	}
}

// NewTestClient creates a buffer-backed client without a live socket for Hub unit/stress tests.
func NewTestClient(hub *Hub) (*Client, <-chan []byte) {
	ch := make(chan []byte, SendChannelBuffer)
	c := &Client{
		hub:  hub,
		send: ch,
	}
	return c, ch
}

func (c *Client) trySend(msg []byte) bool {
	if c.closed.Load() {
		return false
	}
	defer func() {
		// Guard against concurrent closeSend during shutdown.
		_ = recover()
	}()
	select {
	case c.send <- msg:
		return true
	default:
		return false
	}
}

func (c *Client) closeSend() {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		close(c.send)
	})
}

// StartPumps launches the client's read and write goroutines.
func (c *Client) StartPumps() {
	c.wg.Add(2)
	go c.writePump()
	go c.readPump()
}

// waitPumps waits for both pump goroutines to exit, or closes the connection if timeout expires.
func (c *Client) waitPumps(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		if c.conn != nil {
			_ = c.conn.Close()
		}
		<-done
	}
}

func (c *Client) readPump() {
	defer func() {
		c.hub.Unregister(c)
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.wg.Done()
	}()

	c.conn.SetReadLimit(MaxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(PongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(PongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(PingPeriod)
	defer func() {
		ticker.Stop()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.wg.Done()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(WriteWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(WriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
