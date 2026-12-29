package websocket

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	gws "github.com/gorilla/websocket"
)

const (
	writeTimeout = 10 * time.Second
	pongTimeout  = 60 * time.Second
	pingInterval = 45 * time.Second
	sendBuffer   = 16
	maxReadBytes = 512
)

// client is one browser connection. gorilla allows a single concurrent writer,
// so all writes go through the send channel to writeLoop.
type client struct {
	id       string
	conn     *gws.Conn
	send     chan []byte
	observer bool // Watches without counting as audience, like the poll's owner.
}

// enqueue never blocks. It reports false when the client's buffer is full.
func (c *client) enqueue(payload []byte) bool {
	select {
	case c.send <- payload:
		return true
	default:
		return false
	}
}

// Upgrader accepts WebSocket handshakes from the allowed origins. Browsers do
// not apply CORS to WebSockets, so the server has to check Origin itself.
func Upgrader(allowedOrigins []string) *gws.Upgrader {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = true
	}
	return &gws.Upgrader{
		HandshakeTimeout: 10 * time.Second,
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			return origin == "" || allowed[origin] // Non-browser clients send none.
		},
	}
}

// Serve runs a connection until it closes. Observers get every event but are
// left out of the viewer count.
func (h *Hub) Serve(conn *gws.Conn, pollID string, observer bool) {
	c := &client{id: rand.Text(), conn: conn, send: make(chan []byte, sendBuffer), observer: observer}

	// Join the room before reading the snapshot. A vote landing in between is
	// then delivered as an event, not lost in the gap.
	h.add(pollID, c)
	defer h.remove(pollID, c)
	h.sendSnapshot(pollID, c)

	go c.writeLoop()
	c.readLoop()
}

func (h *Hub) sendSnapshot(pollID string, c *client) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	events, err := h.snapshot(ctx, pollID)
	if err != nil {
		slog.Warn("load snapshot for new viewer", "poll", pollID, "error", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.rooms[pollID]
	if !ok {
		return
	}
	if _, connected := r.clients[c]; !connected {
		return // The send channel is closed once a client is detached.
	}
	for _, event := range events {
		if event.Poll != nil && event.Poll.Revision < r.revision {
			continue // The poll changed while this was loading. That event is on its way.
		}
		if payload, err := json.Marshal(event); err == nil {
			c.enqueue(payload)
		}
	}
}

// readLoop discards input but must run: it is how gorilla handles pongs and
// notices that the other side has gone.
func (c *client) readLoop() {
	defer c.conn.Close()
	c.conn.SetReadLimit(maxReadBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongTimeout))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongTimeout))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (c *client) writeLoop() {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	defer c.conn.Close()
	for {
		select {
		case payload, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if !ok {
				_ = c.conn.WriteMessage(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseGoingAway, ""))
				return
			}
			if err := c.conn.WriteMessage(gws.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.conn.WriteMessage(gws.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
