package tests

import (
	"fmt"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/services"
)

// An owner switches a poll to sign-in-only at the moment of the first vote.
// The vote may win or the change may win, but not both.
func TestRuleChangeRacingWithFirstVote(t *testing.T) {
	s := newWorld(t).start()
	owner := s.signup("a@example.com")
	both := 0
	for i := range 200 {
		owner["X-Test-IP"] = fmt.Sprintf("10.1.0.%d", i) // Own rate limit bucket.
		poll, voter := s.createPoll(owner, pollInput("A", "B")), s.voter()
		change := pollInput()
		change.RequireLogin = true
		for _, o := range poll.Options {
			change.Options = append(change.Options, services.OptionInput{ID: o.ID, Text: o.Text})
		}
		var voted, changed int
		parallel(2, func(n int) {
			if n == 0 {
				voted, _ = s.call("POST", votePath(poll), voter, choose(poll.Options[0].ID))
			} else {
				changed, _ = s.call("PUT", "/api/v1/polls/"+poll.ID, owner, change)
			}
		})
		if voted == 201 && changed == 200 {
			both++
		}
	}
	if both > 0 {
		t.Errorf("%d of 200 sign-in-only polls hold an anonymous vote", both)
	}
}

// Votes that were in flight while their poll was deleted must not stay behind.
func TestDeleteRacingWithVotesLeavesNothingBehind(t *testing.T) {
	w := newWorld(t)
	s := w.start()
	owner := s.signup("a@example.com")
	for i := range 60 {
		owner["X-Test-IP"] = fmt.Sprintf("10.2.0.%d", i)
		poll := s.createPoll(owner, pollInput("A", "B"))
		voters := []headers{s.voter(), s.voter(), s.voter()}
		s.mustCall(201, "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID), nil)
		parallel(4, func(n int) {
			if n == 3 {
				s.call("DELETE", "/api/v1/polls/"+poll.ID, owner, nil)
				return
			}
			s.call("POST", votePath(poll), voters[n], choose(poll.Options[0].ID))
		})
	}
	eventually(t, "late votes and counters to be removed", func() bool {
		votes, err := w.db.Collection("votes").CountDocuments(t.Context(), bson.M{})
		tallies, keysErr := w.rdb.Keys(t.Context(), w.cfg.RedisPrefix+":poll:*:tally").Result()
		return err == nil && keysErr == nil && votes == 0 && len(tallies) == 0
	})
}

func TestViewersComingAndGoingLeakNothing(t *testing.T) {
	w := newWorld(t)
	s := w.start()
	poll := s.createPoll(s.signup("a@example.com"), pollInput("A", "B"))
	parallel(400, func(int) { s.watch(poll).conn.Close() })
	viewers := w.cfg.RedisPrefix + ":poll:" + poll.ID + ":viewers"
	channel := w.cfg.RedisPrefix + ":poll:" + poll.ID + ":events"
	eventually(t, "viewers and the subscription to be gone", func() bool {
		n, err := w.rdb.ZCard(t.Context(), viewers).Result()
		return err == nil && n == 0 && w.rdb.PubSubNumSub(t.Context(), channel).Val()[channel] == 0
	})
}
