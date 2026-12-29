package services

import (
	"context"
	"log/slog"

	"livepoll/backend/models"
)

// Broadcaster sends events to everyone watching a poll.
type Broadcaster interface {
	Broadcast(ctx context.Context, pollID string, event models.Event)
	DeliverLocal(pollID string, event models.Event)
}

type EventPublisher interface {
	Publish(ctx context.Context, pollID string, event models.Event) error
}

// LiveBroadcaster publishes through Redis so that every server instance gets
// the event. When Redis is down it still reaches this instance's viewers.
type LiveBroadcaster struct {
	publisher EventPublisher
	deliver   func(pollID string, event models.Event)
}

func NewLiveBroadcaster(publisher EventPublisher, deliver func(string, models.Event)) *LiveBroadcaster {
	return &LiveBroadcaster{publisher: publisher, deliver: deliver}
}

func (b *LiveBroadcaster) Broadcast(ctx context.Context, pollID string, event models.Event) {
	if err := b.publisher.Publish(ctx, pollID, event); err != nil {
		slog.Warn("publish event, delivering locally", "poll", pollID, "type", event.Type, "error", err)
		b.deliver(pollID, event)
	}
}

func (b *LiveBroadcaster) DeliverLocal(pollID string, event models.Event) { b.deliver(pollID, event) }
