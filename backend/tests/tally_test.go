package tests

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
	"livepoll/backend/redis"
)

func TestTallyCountsEachVoteOnceAndRefusesPartialData(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	tally := redis.NewTally(w.rdb, redis.Keys{Prefix: w.cfg.RedisPrefix})
	poll := &models.Poll{ID: bson.NewObjectID(), Options: []models.Option{{ID: "aa"}, {ID: "bb"}}}
	votes := []models.Vote{
		{ID: bson.NewObjectID(), OptionIDs: []string{"aa"}},
		{ID: bson.NewObjectID(), OptionIDs: []string{"aa", "bb"}},
	}

	if _, err := tally.Record(ctx, poll, &votes[0]); !errors.Is(err, redis.ErrCold) {
		t.Fatalf("Record on an empty Redis = %v, want ErrCold", err)
	}
	if err := tally.Load(ctx, poll.ID.Hex(), votes[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := tally.Finish(ctx, poll, 2); !errors.Is(err, redis.ErrCold) {
		t.Fatalf("Finish with one of two votes = %v, want ErrCold", err)
	}
	if err := tally.Load(ctx, poll.ID.Hex(), votes); err != nil {
		t.Fatal(err)
	}
	if _, err := tally.Finish(ctx, poll, 2); err != nil {
		t.Fatal(err)
	}
	got, err := tally.Record(ctx, poll, &votes[1]) // Already counted.
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalVotes != 2 || got.Counts["aa"] != 2 || got.Counts["bb"] != 1 {
		t.Errorf("results = %+v", got)
	}
}
