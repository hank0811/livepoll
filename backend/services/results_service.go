package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/sync/singleflight"

	"livepoll/backend/models"
	"livepoll/backend/redis"
)

const (
	loadBatchSize  = 500
	rebuildTimeout = 60 * time.Second
	retryInterval  = 3 * time.Second
	verifyInterval = 60 * time.Second
	inFlightGrace  = 200 * time.Millisecond
	rebuildTries   = 5
)

// TallyStore is the Redis side of the results.
type TallyStore interface {
	Record(ctx context.Context, poll *models.Poll, vote *models.Vote) (models.Results, error)
	Load(ctx context.Context, pollID string, votes []models.Vote) error
	Finish(ctx context.Context, poll *models.Poll, loaded int64) (models.Results, error)
	Read(ctx context.Context, poll *models.Poll) (models.Results, error)
	Delete(ctx context.Context, pollID string) error
}

// VoteStore is the MongoDB side of the results.
type VoteStore interface {
	Create(ctx context.Context, vote *models.Vote) error
	FindByVoter(ctx context.Context, pollID bson.ObjectID, voterKey string) (*models.Vote, error)
	Count(ctx context.Context, pollID bson.ObjectID) (int64, error)
	ForEachBatch(ctx context.Context, pollID bson.ObjectID, size int, fn func([]models.Vote) error) error
	Tally(ctx context.Context, pollID bson.ObjectID) (map[string]int64, int64, error)
	DeleteByPoll(ctx context.Context, pollID bson.ObjectID) error
}

// ResultsService keeps the Redis counters equal to the votes in MongoDB.
//
// MongoDB is the source of truth and Redis is a fast copy. The copy can fall
// behind in three ways, and each has its own repair:
//
//   - Redis lost the key (restart, eviction): Record and Read report ErrCold
//     and the tally is rebuilt before it is used.
//   - Redis failed while a vote was being counted: the poll is marked dirty
//     and retried until it succeeds.
//   - The server stopped between saving and counting a vote: totals are
//     compared with MongoDB on first use and then once a minute.
//
// All three use the same rebuild, which is safe to run at any time because
// applying a vote twice has no effect.
type ResultsService struct {
	votes VoteStore
	polls PollStore
	tally TallyStore
	live  Broadcaster

	rebuilds singleflight.Group

	mu       sync.Mutex
	verified map[string]time.Time
	dirty    map[string]bson.ObjectID
}

func NewResultsService(votes VoteStore, polls PollStore, tally TallyStore, live Broadcaster) *ResultsService {
	return &ResultsService{
		votes: votes, polls: polls, tally: tally, live: live,
		verified: make(map[string]time.Time), dirty: make(map[string]bson.ObjectID),
	}
}

// Record counts a vote that is already stored in MongoDB. It never fails the
// request: at this point the vote is safe and only the live copy can lag.
func (s *ResultsService) Record(ctx context.Context, poll *models.Poll, vote *models.Vote) (models.Results, error) {
	results, err := s.tally.Record(ctx, poll, vote)
	for try := 0; try < rebuildTries && errors.Is(err, redis.ErrCold); try++ {
		if _, err = s.rebuild(poll); err == nil {
			// The rebuild may be shared with another request and may have
			// started before this vote was saved, so apply the vote again.
			results, err = s.tally.Record(ctx, poll, vote)
		}
	}
	if err == nil {
		return results, nil
	}

	slog.Error("count vote in redis, will retry", "poll", poll.ID.Hex(), "error", err)
	s.markDirty(poll.ID)
	results, err = s.fromMongo(ctx, poll)
	if err == nil {
		s.live.DeliverLocal(poll.ID.Hex(), models.Event{Type: models.EventResults, Results: &results})
	}
	return results, err
}

// Get returns the current results from Redis, repairing the copy when needed
// and falling back to MongoDB when Redis is down.
func (s *ResultsService) Get(ctx context.Context, poll *models.Poll) (models.Results, error) {
	results, err := s.tally.Read(ctx, poll)
	if errors.Is(err, redis.ErrCold) {
		results, err = s.rebuild(poll)
	} else if err == nil && !s.recentlyVerified(poll.ID.Hex()) {
		results, err = s.verify(ctx, poll, results)
	}
	if err != nil {
		slog.Warn("read results from redis, using mongodb", "poll", poll.ID.Hex(), "error", err)
		return s.fromMongo(ctx, poll)
	}
	return results, nil
}

func (s *ResultsService) Delete(ctx context.Context, pollID bson.ObjectID) error {
	s.mu.Lock()
	delete(s.verified, pollID.Hex())
	delete(s.dirty, pollID.Hex())
	s.mu.Unlock()
	return s.tally.Delete(ctx, pollID.Hex())
}

// Run repairs counters in the background until ctx ends. activePolls lists the
// polls being watched, which are checked even if nobody reloads the page.
func (s *ResultsService) Run(ctx context.Context, activePolls func() []string) {
	retry, verify := time.NewTicker(retryInterval), time.NewTicker(verifyInterval)
	defer retry.Stop()
	defer verify.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-retry.C:
			s.retryDirty(ctx)
		case <-verify.C:
			s.forgetOldChecks()
			for _, hex := range activePolls() {
				if id, err := bson.ObjectIDFromHex(hex); err == nil {
					if poll, err := s.polls.FindByID(ctx, id); err == nil {
						_, _ = s.Get(ctx, poll)
					}
				}
			}
		}
	}
}

func (s *ResultsService) retryDirty(ctx context.Context) {
	s.mu.Lock()
	ids := make([]bson.ObjectID, 0, len(s.dirty))
	for _, id := range s.dirty {
		ids = append(ids, id)
	}
	s.mu.Unlock()

	for _, id := range ids {
		poll, err := s.polls.FindByID(ctx, id)
		if errors.Is(err, models.ErrNotFound) {
			s.clearDirty(id)
			continue
		}
		if err != nil {
			return
		}
		// Clear first: a vote failing during the rebuild marks it again.
		s.clearDirty(id)
		if _, err := s.rebuild(poll); err != nil {
			s.markDirty(id)
			return // Redis is still down, so the others would fail as well.
		}
		slog.Info("live counters repaired", "poll", id.Hex())
	}
}

// verify compares the Redis total with MongoDB. MongoDB is counted first, so a
// smaller Redis total means a vote is missing or still being counted. A short
// second look rules out the latter before paying for a rebuild.
func (s *ResultsService) verify(ctx context.Context, poll *models.Poll, current models.Results) (models.Results, error) {
	stored, err := s.votes.Count(ctx, poll.ID)
	if err != nil {
		return current, nil // The Redis copy is still the best answer.
	}
	if current, err = s.tally.Read(ctx, poll); err == nil && current.TotalVotes < stored {
		select {
		case <-ctx.Done():
			return current, ctx.Err()
		case <-time.After(inFlightGrace):
		}
		current, err = s.tally.Read(ctx, poll)
	}
	if errors.Is(err, redis.ErrCold) || (err == nil && current.TotalVotes < stored) {
		slog.Warn("live counters were behind, rebuilding", "poll", poll.ID.Hex(), "redis", current.TotalVotes, "mongodb", stored)
		return s.rebuild(poll)
	}
	if err != nil {
		return current, err
	}
	s.markVerified(poll.ID.Hex())
	return current, nil
}

// rebuild applies every stored vote to Redis. Simultaneous callers on this
// server share one run. Two servers may rebuild at once, which is harmless.
func (s *ResultsService) rebuild(poll *models.Poll) (models.Results, error) {
	id := poll.ID.Hex()
	value, err, _ := s.rebuilds.Do(id, func() (any, error) {
		// Not tied to one request, because others may be waiting for it.
		ctx, cancel := context.WithTimeout(context.Background(), rebuildTimeout)
		defer cancel()
		var results models.Results
		err := redis.ErrCold
		for try := 0; try < rebuildTries && errors.Is(err, redis.ErrCold); try++ {
			results, err = s.loadAll(ctx, poll)
		}
		if err == nil {
			s.markVerified(id)
		}
		return results, err
	})
	return value.(models.Results), err
}

// loadAll makes one pass over the stored votes. It returns ErrCold if Redis
// lost data during the pass.
func (s *ResultsService) loadAll(ctx context.Context, poll *models.Poll) (models.Results, error) {
	var loaded int64
	err := s.votes.ForEachBatch(ctx, poll.ID, loadBatchSize, func(batch []models.Vote) error {
		loaded += int64(len(batch))
		return s.tally.Load(ctx, poll.ID.Hex(), batch)
	})
	if err != nil {
		return models.Results{}, err
	}
	return s.tally.Finish(ctx, poll, loaded)
}

func (s *ResultsService) fromMongo(ctx context.Context, poll *models.Poll) (models.Results, error) {
	counts, total, err := s.votes.Tally(ctx, poll.ID)
	if err != nil {
		return models.Results{}, err
	}
	for _, id := range poll.OptionIDs() {
		if _, ok := counts[id]; !ok {
			counts[id] = 0
		}
	}
	return models.Results{PollID: poll.ID.Hex(), Counts: counts, TotalVotes: total}, nil
}

func (s *ResultsService) recentlyVerified(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.verified[id]) < verifyInterval
}

func (s *ResultsService) markVerified(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verified[id] = time.Now()
}

func (s *ResultsService) forgetOldChecks() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, at := range s.verified {
		if time.Since(at) >= verifyInterval {
			delete(s.verified, id)
		}
	}
}

func (s *ResultsService) markDirty(id bson.ObjectID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirty[id.Hex()] = id
}

func (s *ResultsService) clearDirty(id bson.ObjectID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.dirty, id.Hex())
}
