package redis

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"livepoll/backend/models"
)

// ErrCold means Redis has no complete tally for a poll, for example after a
// restart or an eviction. The caller must rebuild it from MongoDB.
var ErrCold = errors.New("tally is not loaded")

// tallyTTL drops the counters of inactive polls. They are rebuilt on demand.
const tallyTTL = 7 * 24 * time.Hour

// A tally is ONE hash per poll:
//
//	ready        "1" once every MongoDB vote has been applied
//	total        number of voters
//	o:<option>   votes for one option
//	v:<voteID>   marker showing that this vote was already counted
//
// The markers make counting idempotent: applying a vote twice has no effect.
// That is what lets a rebuild run at the same time as live votes without locks
// and still end on the exact number. Keeping markers and counts in one key
// means Redis can only ever lose both together.
const luaApply = `
local function apply(key, encoded)
  local voteID, chosen = string.match(encoded, '^([^:]+):(.*)$')
  if redis.call('HSETNX', key, 'v:' .. voteID, 1) == 1 then
    redis.call('HINCRBY', key, 'total', 1)
    for optionID in string.gmatch(chosen, '[^,]+') do
      redis.call('HINCRBY', key, 'o:' .. optionID, 1)
    end
  end
end
`

// luaPublish reads the tally and publishes it. Running inside the same script
// as the increment means events leave Redis in the order votes were counted.
const luaPublish = `
local function publish(key, channel, pollID, optionIDs)
  local counts = {}
  for _, id in ipairs(optionIDs) do
    counts[id] = tonumber(redis.call('HGET', key, 'o:' .. id) or '0')
  end
  local results = {
    pollId = pollID,
    counts = counts,
    totalVotes = tonumber(redis.call('HGET', key, 'total') or '0')
  }
  redis.call('PUBLISH', channel, cjson.encode({type = 'results', results = results}))
  return cjson.encode(results)
end
`

var (
	// KEYS: tally. ARGV: channel, pollID, ttl, vote, option IDs...
	recordScript = goredis.NewScript(luaApply + luaPublish + `
if redis.call('HEXISTS', KEYS[1], 'ready') == 0 then return false end
apply(KEYS[1], ARGV[4])
redis.call('EXPIRE', KEYS[1], ARGV[3])
return publish(KEYS[1], ARGV[1], ARGV[2], {unpack(ARGV, 5)})
`)

	// KEYS: tally. ARGV: ttl, votes...
	loadScript = goredis.NewScript(luaApply + `
for i = 2, #ARGV do apply(KEYS[1], ARGV[i]) end
redis.call('EXPIRE', KEYS[1], ARGV[1])
return #ARGV - 1
`)

	// KEYS: tally. ARGV: channel, pollID, ttl, votes loaded, option IDs...
	finishScript = goredis.NewScript(luaPublish + `
local total = tonumber(redis.call('HGET', KEYS[1], 'total') or '0')
if total < tonumber(ARGV[4]) then return false end
redis.call('HSET', KEYS[1], 'ready', 1)
redis.call('EXPIRE', KEYS[1], ARGV[3])
return publish(KEYS[1], ARGV[1], ARGV[2], {unpack(ARGV, 5)})
`)
)

// Tally stores the live vote counters.
type Tally struct {
	rdb  *goredis.Client
	keys Keys
}

func NewTally(rdb *goredis.Client, keys Keys) *Tally { return &Tally{rdb: rdb, keys: keys} }

// Record counts one vote and publishes the new results, atomically. It returns
// ErrCold when the tally must be rebuilt first.
func (t *Tally) Record(ctx context.Context, poll *models.Poll, vote *models.Vote) (models.Results, error) {
	id := poll.ID.Hex()
	args := []any{t.keys.Events(id), id, int(tallyTTL.Seconds()), encodeVote(vote)}
	return runForResults(ctx, t.rdb, recordScript, t.keys.Tally(id), appendIDs(args, poll))
}

// Load applies a batch of stored votes. Votes already counted are skipped.
func (t *Tally) Load(ctx context.Context, pollID string, votes []models.Vote) error {
	args := make([]any, 0, len(votes)+1)
	args = append(args, int(tallyTTL.Seconds()))
	for i := range votes {
		args = append(args, encodeVote(&votes[i]))
	}
	return loadScript.Run(ctx, t.rdb, []string{t.keys.Tally(pollID)}, args...).Err()
}

// Finish marks a rebuilt tally as complete and publishes it. It returns ErrCold
// when Redis holds fewer votes than were loaded, which means the data was lost
// halfway through the rebuild and marking it complete would be wrong.
func (t *Tally) Finish(ctx context.Context, poll *models.Poll, loaded int64) (models.Results, error) {
	id := poll.ID.Hex()
	args := []any{t.keys.Events(id), id, int(tallyTTL.Seconds()), loaded}
	return runForResults(ctx, t.rdb, finishScript, t.keys.Tally(id), appendIDs(args, poll))
}

// Read returns the current results, or ErrCold when there is no full tally.
func (t *Tally) Read(ctx context.Context, poll *models.Poll) (models.Results, error) {
	fields := []string{"ready", "total"}
	for _, id := range poll.OptionIDs() {
		fields = append(fields, "o:"+id)
	}
	values, err := t.rdb.HMGet(ctx, t.keys.Tally(poll.ID.Hex()), fields...).Result()
	if err != nil {
		return models.Results{}, err
	}
	if values[0] == nil {
		return models.Results{}, ErrCold
	}
	results := models.Results{
		PollID: poll.ID.Hex(), TotalVotes: toInt(values[1]),
		Counts: make(map[string]int64, len(poll.Options)),
	}
	for i, id := range poll.OptionIDs() {
		results.Counts[id] = toInt(values[i+2])
	}
	return results, nil
}

func (t *Tally) Delete(ctx context.Context, pollID string) error {
	return t.rdb.Del(ctx, t.keys.Tally(pollID), t.keys.Presence(pollID)).Err()
}

func runForResults(ctx context.Context, rdb *goredis.Client, script *goredis.Script, key string, args []any) (models.Results, error) {
	raw, err := script.Run(ctx, rdb, []string{key}, args...).Text()
	if errors.Is(err, goredis.Nil) {
		return models.Results{}, ErrCold
	}
	if err != nil {
		return models.Results{}, err
	}
	var results models.Results
	err = json.Unmarshal([]byte(raw), &results)
	return results, err
}

// encodeVote packs a vote as "voteID:option,option". Both kinds of ID are
// server-generated hex, so the separators cannot appear inside them.
func encodeVote(v *models.Vote) string {
	return v.ID.Hex() + ":" + strings.Join(v.OptionIDs, ",")
}

func appendIDs(args []any, poll *models.Poll) []any {
	for _, id := range poll.OptionIDs() {
		args = append(args, id)
	}
	return args
}

func toInt(v any) int64 {
	s, _ := v.(string)
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
