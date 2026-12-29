package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Vote is one participant's submission. VoterKey is a keyed hash, never a raw
// identifier. A unique index on (pollId, voterKey) enforces one vote each.
type Vote struct {
	ID        bson.ObjectID `bson:"_id,omitempty"`
	PollID    bson.ObjectID `bson:"pollId"`
	VoterKey  string        `bson:"voterKey"`
	OptionIDs []string      `bson:"optionIds"`
	CreatedAt time.Time     `bson:"createdAt"`
}

// Results is a full snapshot of a poll's tally. TotalVotes counts voters, so
// in multiple-choice polls the option counts can add up to more than it.
type Results struct {
	PollID     string           `json:"pollId"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"totalVotes"`
}
