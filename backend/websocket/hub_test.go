package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"livepoll/backend/models"
)

type noRedis struct{}

func (noRedis) Subscribe(context.Context, string) error        { return nil }
func (noRedis) Unsubscribe(context.Context, string) error      { return nil }
func (noRedis) Touch(context.Context, string, ...string) error { return nil }
func (noRedis) Leave(context.Context, string, string) error    { return nil }
func (noRedis) Announce(context.Context, string) error         { return nil }

func pollEvent(status models.PollStatus, revision int64) models.Event {
	return models.Event{Type: models.EventPoll, Poll: &models.PollView{Status: status, Revision: revision}}
}

// lastPoll connects a viewer and returns the last poll state it was sent.
func lastPoll(t *testing.T, h *Hub, afterJoin func()) models.PollView {
	t.Helper()
	upgrader := Upgrader(nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, err := upgrader.Upgrade(w, r, nil); err == nil {
			h.Serve(conn, "p", false)
		}
	}))
	defer server.Close()
	conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	afterJoin()

	var last models.PollView
	_ = conn.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
	for {
		var e models.Event
		if conn.ReadJSON(&e) != nil {
			return last
		}
		if e.Poll != nil {
			last = *e.Poll
		}
	}
}

// The owner closes the poll while a new viewer's snapshot is still loading.
func TestSlowSnapshotDoesNotReopenAClosedPoll(t *testing.T) {
	loading, release := make(chan struct{}), make(chan struct{})
	h := NewHub(noRedis{}, noRedis{}, func(context.Context, string) ([]models.Event, error) {
		close(loading)
		<-release
		return []models.Event{pollEvent(models.StatusOpen, 1)}, nil
	})
	got := lastPoll(t, h, func() {
		<-loading
		h.Deliver("p", pollEvent(models.StatusClosed, 2))
		time.Sleep(200 * time.Millisecond) // Past the flush.
		close(release)
	})
	if got.Status != models.StatusClosed {
		t.Errorf("viewer ends on %q, want closed", got.Status)
	}
}

// The same with the snapshot that follows a Redis reconnect.
func TestSlowResyncDoesNotReopenAClosedPoll(t *testing.T) {
	h := NewHub(noRedis{}, noRedis{}, func(context.Context, string) ([]models.Event, error) { return nil, nil })
	got := lastPoll(t, h, func() {
		for len(h.ActivePolls()) == 0 {
			time.Sleep(time.Millisecond)
		}
		h.Deliver("p", pollEvent(models.StatusClosed, 2))
		h.Deliver("p", pollEvent(models.StatusOpen, 1))
	})
	if got.Status != models.StatusClosed {
		t.Errorf("viewer ends on %q, want closed", got.Status)
	}
}
