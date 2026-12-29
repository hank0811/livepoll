package redis

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	goredis "github.com/redis/go-redis/v9"

	"livepoll/backend/models"
)

// Events publishes and receives poll events. Every server instance subscribes
// only to the polls its own visitors are watching.
type Events struct {
	rdb    *goredis.Client
	keys   Keys
	pubsub *goredis.PubSub
}

func NewEvents(rdb *goredis.Client, keys Keys) *Events {
	// Subscribing to nothing gives one connection whose channel list can grow
	// and shrink. go-redis reconnects it and restores the list after a drop.
	return &Events{rdb: rdb, keys: keys, pubsub: rdb.Subscribe(context.Background())}
}

func (e *Events) Publish(ctx context.Context, pollID string, event models.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return e.rdb.Publish(ctx, e.keys.Events(pollID), payload).Err()
}

// Subscribe starts listening to a poll. An error only means Redis is not
// reachable right now: the channel is remembered and retried on reconnect.
func (e *Events) Subscribe(ctx context.Context, pollID string) error {
	return e.pubsub.Subscribe(ctx, e.keys.Events(pollID))
}

func (e *Events) Unsubscribe(ctx context.Context, pollID string) error {
	return e.pubsub.Unsubscribe(ctx, e.keys.Events(pollID))
}

// Listen delivers events until ctx ends. onReady runs each time Redis confirms
// a subscription, including after a reconnect. Pub/Sub does not store
// messages, so that is the moment to send fresh state for anything missed.
func (e *Events) Listen(ctx context.Context, onEvent func(pollID string, event models.Event), onReady func(pollID string)) {
	messages := e.pubsub.ChannelWithSubscriptions(goredis.WithChannelSize(1000))
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				return
			}
			switch m := message.(type) {
			case *goredis.Subscription:
				if m.Kind == "subscribe" {
					onReady(e.pollID(m.Channel))
				}
			case *goredis.Message:
				var event models.Event
				if err := json.Unmarshal([]byte(m.Payload), &event); err != nil {
					slog.Warn("ignoring malformed event", "channel", m.Channel, "error", err)
					continue
				}
				onEvent(e.pollID(m.Channel), event)
			}
		}
	}
}

func (e *Events) Close() error { return e.pubsub.Close() }

func (e *Events) pollID(channel string) string {
	id := strings.TrimPrefix(channel, e.keys.Prefix+":poll:")
	return strings.TrimSuffix(id, ":events")
}
