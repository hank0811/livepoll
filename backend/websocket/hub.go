// Package websocket keeps browser connections grouped by poll and pushes poll
// events to them.
package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"livepoll/backend/models"
)

const (
	// flushInterval caps how often one poll is sent to its viewers. Each event
	// is a full snapshot, so skipping the ones in between loses nothing.
	flushInterval     = 100 * time.Millisecond
	heartbeatInterval = 20 * time.Second
	redisCallTimeout  = 3 * time.Second
)

// Subscriber is the part of Redis Pub/Sub that the hub needs.
type Subscriber interface {
	Subscribe(ctx context.Context, pollID string) error
	Unsubscribe(ctx context.Context, pollID string) error
}

// PresenceTracker counts viewers across all server instances.
type PresenceTracker interface {
	Touch(ctx context.Context, pollID string, viewerIDs ...string) error
	Leave(ctx context.Context, pollID, viewerID string) error
	Announce(ctx context.Context, pollID string) error
}

// SnapshotFunc loads the current state of a poll as events.
type SnapshotFunc func(ctx context.Context, pollID string) ([]models.Event, error)

// Hub owns one room per watched poll.
type Hub struct {
	mu       sync.Mutex
	rooms    map[string]*room
	events   Subscriber
	presence PresenceTracker
	snapshot SnapshotFunc

	// subMu keeps subscribe and unsubscribe calls in order, so a quick
	// leave-and-rejoin cannot end up unsubscribed.
	subMu      sync.Mutex
	subscribed map[string]bool
}

type room struct {
	clients   map[*client]struct{}
	pending   map[models.EventType]models.Event
	scheduled bool
	lastFlush time.Time
	lastTotal int64
	revision  int64 // Newest poll state seen.
}

func NewHub(events Subscriber, presence PresenceTracker, snapshot SnapshotFunc) *Hub {
	return &Hub{
		rooms: make(map[string]*room), subscribed: make(map[string]bool),
		events: events, presence: presence, snapshot: snapshot,
	}
}

// Run refreshes viewer presence until ctx ends, then closes every connection.
func (h *Hub) Run(ctx context.Context) {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.closeAll()
			return
		case <-ticker.C:
			for pollID, ids := range h.viewerIDs() {
				callCtx, cancel := context.WithTimeout(ctx, redisCallTimeout)
				if err := h.presence.Touch(callCtx, pollID, ids...); err != nil {
					slog.Warn("refresh presence", "poll", pollID, "error", err)
				}
				cancel()
			}
		}
	}
}

// ActivePolls lists polls with at least one viewer on this instance.
func (h *Hub) ActivePolls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make([]string, 0, len(h.rooms))
	for id := range h.rooms {
		ids = append(ids, id)
	}
	return ids
}

// Deliver queues an event for everyone watching a poll on this instance.
func (h *Hub) Deliver(pollID string, event models.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.rooms[pollID]
	if !ok {
		return
	}
	if event.Type == models.EventResults {
		if event.Results == nil || event.Results.TotalVotes < r.lastTotal {
			return // Votes are never removed, so a lower total is an old snapshot.
		}
		r.lastTotal = event.Results.TotalVotes
	}
	if event.Type == models.EventPoll {
		if event.Poll == nil || event.Poll.Revision < r.revision {
			return // Loaded before a change that viewers already know about.
		}
		r.revision = event.Poll.Revision
	}
	r.pending[event.Type] = event
	if r.scheduled {
		return
	}
	r.scheduled = true
	// Zero or negative after a quiet spell, so a lone vote goes out at once.
	wait := flushInterval - time.Since(r.lastFlush)
	time.AfterFunc(max(wait, 0), func() { h.flush(pollID, r) })
}

// Resync reloads a poll and sends it to its viewers. It runs whenever Redis
// confirms a subscription, which covers events missed during an outage.
func (h *Hub) Resync(pollID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	events, err := h.snapshot(ctx, pollID)
	if err != nil {
		slog.Warn("resync poll", "poll", pollID, "error", err)
		return
	}
	for _, event := range events {
		h.Deliver(pollID, event)
	}
}

func (h *Hub) flush(pollID string, r *room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r.scheduled = false
	r.lastFlush = time.Now()
	for eventType, event := range r.pending {
		delete(r.pending, eventType)
		payload, err := json.Marshal(event)
		if err != nil {
			slog.Error("encode event", "poll", pollID, "error", err)
			continue
		}
		for c := range r.clients {
			if !c.enqueue(payload) {
				// Too slow to keep up. Drop it: the browser reconnects and
				// starts from a fresh snapshot.
				h.detach(pollID, r, c)
			}
		}
	}
}

func (h *Hub) add(pollID string, c *client) {
	h.mu.Lock()
	r, ok := h.rooms[pollID]
	if !ok {
		r = &room{clients: make(map[*client]struct{}), pending: make(map[models.EventType]models.Event)}
		h.rooms[pollID] = r
	}
	r.clients[c] = struct{}{}
	h.mu.Unlock()

	h.syncSubscription(pollID)
	h.withRedis("join poll", pollID, func(ctx context.Context) error {
		if c.observer {
			return h.presence.Announce(ctx, pollID)
		}
		return h.presence.Touch(ctx, pollID, c.id)
	})
}

func (h *Hub) remove(pollID string, c *client) {
	h.mu.Lock()
	if r, ok := h.rooms[pollID]; ok {
		h.detach(pollID, r, c)
	}
	h.mu.Unlock()

	h.syncSubscription(pollID)
	if c.observer {
		return
	}
	h.withRedis("leave poll", pollID, func(ctx context.Context) error {
		return h.presence.Leave(ctx, pollID, c.id)
	})
}

// detach removes a client from its room. The caller must hold h.mu.
func (h *Hub) detach(pollID string, r *room, c *client) {
	if _, ok := r.clients[c]; !ok {
		return
	}
	delete(r.clients, c)
	close(c.send)
	if len(r.clients) == 0 && h.rooms[pollID] == r {
		delete(h.rooms, pollID)
	}
}

// syncSubscription makes the Redis subscription match whether the poll has
// viewers right now.
func (h *Hub) syncSubscription(pollID string) {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	h.mu.Lock()
	_, wanted := h.rooms[pollID]
	h.mu.Unlock()

	switch {
	case wanted && !h.subscribed[pollID]:
		h.subscribed[pollID] = true
		h.withRedis("subscribe", pollID, func(ctx context.Context) error { return h.events.Subscribe(ctx, pollID) })
	case !wanted && h.subscribed[pollID]:
		delete(h.subscribed, pollID)
		h.withRedis("unsubscribe", pollID, func(ctx context.Context) error { return h.events.Unsubscribe(ctx, pollID) })
	}
}

func (h *Hub) withRedis(action, pollID string, call func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), redisCallTimeout)
	defer cancel()
	if err := call(ctx); err != nil {
		slog.Warn("redis unavailable for live updates", "action", action, "poll", pollID, "error", err)
	}
}

func (h *Hub) viewerIDs() map[string][]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make(map[string][]string, len(h.rooms))
	for pollID, r := range h.rooms {
		for c := range r.clients {
			if !c.observer {
				ids[pollID] = append(ids[pollID], c.id)
			}
		}
	}
	return ids
}

func (h *Hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for pollID, r := range h.rooms {
		for c := range r.clients {
			h.detach(pollID, r, c)
		}
	}
}
