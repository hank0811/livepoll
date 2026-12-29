package models

// EventType names a message sent through Redis Pub/Sub and on to browsers.
type EventType string

const (
	EventResults  EventType = "results"
	EventPoll     EventType = "poll"
	EventPresence EventType = "presence"
	EventDeleted  EventType = "deleted"
)

// Event is the single envelope used on Pub/Sub and WebSocket connections.
// Only the field matching Type is set.
type Event struct {
	Type    EventType `json:"type"`
	Results *Results  `json:"results,omitempty"`
	Poll    *PollView `json:"poll,omitempty"`
	Viewers *int64    `json:"viewers,omitempty"`
}
