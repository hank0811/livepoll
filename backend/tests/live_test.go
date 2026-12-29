package tests

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
)

func TestVoteReachesViewersOnEveryInstance(t *testing.T) {
	w := newWorld(t)
	first, second := w.start(), w.start()
	poll := first.createPoll(first.signup("a@example.com"), pollInput("Go", "Rust"))

	onFirst, onSecond := first.watch(poll), second.watch(poll)
	first.mustCall(201, "POST", votePath(poll), first.voter(), choose(poll.Options[0].ID), nil)

	for _, viewer := range []*watcher{onFirst, onSecond} {
		viewer.waitFor("the vote", func(l map[models.EventType]models.Event) bool {
			r := l[models.EventResults].Results
			return r.TotalVotes == 1 && r.Counts[poll.Options[0].ID] == 1 && r.Counts[poll.Options[1].ID] == 0
		})
		viewer.waitFor("two viewers", func(l map[models.EventType]models.Event) bool {
			v := l[models.EventPresence].Viewers
			return v != nil && *v == 2
		})
	}
	owner := second.connect(poll, "?observer=1")
	owner.waitFor("two viewers, not counting itself", func(l map[models.EventType]models.Event) bool {
		v := l[models.EventPresence].Viewers
		return v != nil && *v == 2
	})
	_ = onSecond.conn.Close()
	onFirst.waitFor("one viewer left", func(l map[models.EventType]models.Event) bool {
		return *l[models.EventPresence].Viewers == 1
	})
}

func TestManyVotersAtOnce(t *testing.T) {
	const voters = 500
	w := newWorld(t)
	servers := []*server{w.start(), w.start()}
	poll := servers[0].createPoll(servers[0].signup("a@example.com"), pollInput("A", "B", "C"))
	viewers := []*watcher{servers[0].watch(poll), servers[1].watch(poll)}

	parallel(voters, func(i int) {
		s := servers[i%2]
		if status, body := s.call("POST", votePath(poll), s.voter(), choose(poll.Options[i%3].ID)); status != 201 {
			t.Errorf("vote %d = %d: %s", i, status, body)
		}
	})

	for _, v := range viewers {
		v.waitForTotal(voters)
		v.mu.Lock()
		if !slices.IsSorted(v.totals) {
			t.Error("a viewer saw the total go backwards")
		}
		t.Logf("%d votes reached a viewer in %d messages", voters, len(v.totals))
		v.mu.Unlock()
	}
	got := servers[0].results(poll)
	for i, want := range []int64{167, 167, 166} {
		if got.Counts[poll.Options[i].ID] != want {
			t.Errorf("option %d = %d, want %d", i, got.Counts[poll.Options[i].ID], want)
		}
	}
	if n := w.storedVotes(poll); n != voters {
		t.Errorf("MongoDB has %d votes, want %d", n, voters)
	}
}

func TestOneVoterSubmittingManyTimesAtOnce(t *testing.T) {
	w := newWorld(t)
	servers := []*server{w.start(), w.start()}
	poll := servers[0].createPoll(servers[0].signup("a@example.com"), pollInput("A", "B"))
	voter := servers[0].voter()

	var accepted, duplicates atomic.Int64
	parallel(60, func(i int) {
		switch status, body := servers[i%2].call("POST", votePath(poll), voter, choose(poll.Options[i%2].ID)); status {
		case 201:
			accepted.Add(1)
		case 409:
			duplicates.Add(1)
		default:
			t.Errorf("unexpected %d: %s", status, body)
		}
	})
	if accepted.Load() != 1 || duplicates.Load() != 59 {
		t.Errorf("accepted %d and refused %d, want 1 and 59", accepted.Load(), duplicates.Load())
	}
	if got := servers[0].results(poll).TotalVotes; got != 1 || w.storedVotes(poll) != 1 {
		t.Errorf("total = %d, stored = %d, want 1", got, w.storedVotes(poll))
	}
}

// Redis loses the counters again and again while people are voting. The final
// numbers must still be exact, with nothing lost and nothing counted twice.
func TestCountersSurviveRedisDataLossDuringVoting(t *testing.T) {
	const voters = 400
	w := newWorld(t)
	servers := []*server{w.start(), w.start()}
	poll := servers[0].createPoll(servers[0].signup("a@example.com"), pollInput("A", "B"))
	viewer := servers[0].watch(poll)

	stop, stopped := make(chan struct{}), make(chan struct{})
	var wipes int
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(15 * time.Millisecond):
				w.rdb.Del(context.Background(), w.tallyKey(poll))
				wipes++
			}
		}
	}()
	parallel(voters, func(i int) {
		s := servers[i%2]
		if status, body := s.call("POST", votePath(poll), s.voter(), choose(poll.Options[i%2].ID)); status != 201 {
			t.Errorf("vote = %d: %s", status, body)
		}
	})
	close(stop)
	<-stopped

	got := servers[1].results(poll)
	if got.TotalVotes != voters || got.Counts[poll.Options[0].ID] != voters/2 || got.Counts[poll.Options[1].ID] != voters/2 {
		t.Errorf("after %d wipes results = %+v, want %d split evenly", wipes, got, voters)
	}
	viewer.waitForTotal(voters)
	t.Logf("counters wiped %d times", wipes)
}

func TestVotingContinuesDuringRedisOutage(t *testing.T) {
	w := newWorld(t)
	opts, _ := goredis.ParseURL(w.cfg.RedisURL)
	proxy := newFlakyRedis(t, opts.Addr)
	w.cfg.RedisURL = "redis://" + proxy.addr + "/0"
	s := w.start()
	poll := s.createPoll(s.signup("a@example.com"), pollInput("A", "B"))
	viewer := s.watch(poll)
	vote := func() {
		t.Helper()
		s.mustCall(201, "POST", votePath(poll), s.voter(), choose(poll.Options[0].ID), nil)
	}
	vote()
	viewer.waitForTotal(1)

	proxy.setDown(true)
	vote()
	vote()
	viewer.waitForTotal(3) // Delivered by this instance without Redis.
	if got := s.results(poll).TotalVotes; got != 3 {
		t.Errorf("results during the outage = %d, want 3", got)
	}
	var health struct{ Status string }
	s.mustCall(200, "GET", "/readyz", nil, nil, &health)
	if health.Status != "degraded" {
		t.Errorf("health = %q, want degraded", health.Status)
	}

	proxy.setDown(false)
	eventually(t, "Redis counters to catch up", func() bool {
		total, _ := w.rdb.HGet(context.Background(), w.tallyKey(poll), "total").Int()
		return total == 3
	})
	eventually(t, "Pub/Sub to reconnect", func() bool {
		channel := w.cfg.RedisPrefix + ":poll:" + poll.ID + ":events"
		return w.rdb.PubSubNumSub(context.Background(), channel).Val()[channel] == 1
	})
	vote()
	viewer.waitForTotal(4)
}

// A vote that was saved while no counter was updated, as after a crash.
func TestRestartRepairsUncountedVote(t *testing.T) {
	w := newWorld(t)
	before := w.start()
	poll := before.createPoll(before.signup("a@example.com"), pollInput("A", "B"))
	before.mustCall(201, "POST", votePath(poll), before.voter(), choose(poll.Options[0].ID), nil)

	id, _ := bson.ObjectIDFromHex(poll.ID)
	_, err := w.db.Collection("votes").InsertOne(t.Context(), models.Vote{
		ID: bson.NewObjectID(), PollID: id, VoterKey: "crashed", OptionIDs: []string{poll.Options[1].ID}, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}

	after := w.start()
	got := after.results(poll)
	if got.TotalVotes != 2 || got.Counts[poll.Options[1].ID] != 1 {
		t.Errorf("results after restart = %+v, want both votes", got)
	}
}
