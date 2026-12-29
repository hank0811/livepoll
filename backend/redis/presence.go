package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// PresenceTTL is how long a viewer counts without a refresh. If a server dies
// without cleaning up, its viewers fade out after this time.
const PresenceTTL = 60 * time.Second

// Viewers live in a sorted set scored by expiry time, so counting the active
// ones across all servers is "remove the expired, then count the rest".
var presenceScript = goredis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
local viewers = redis.call('ZCARD', KEYS[1])
redis.call('PUBLISH', ARGV[2], cjson.encode({type = 'presence', viewers = viewers}))
return viewers
`)

type Presence struct {
	rdb  *goredis.Client
	keys Keys
}

func NewPresence(rdb *goredis.Client, keys Keys) *Presence { return &Presence{rdb: rdb, keys: keys} }

// Touch adds or refreshes viewers and announces the new count.
func (p *Presence) Touch(ctx context.Context, pollID string, viewerIDs ...string) error {
	expires := float64(time.Now().Add(PresenceTTL).UnixMilli())
	members := make([]goredis.Z, len(viewerIDs))
	for i, id := range viewerIDs {
		members[i] = goredis.Z{Score: expires, Member: id}
	}
	key := p.keys.Presence(pollID)
	pipe := p.rdb.Pipeline()
	pipe.ZAdd(ctx, key, members...)
	pipe.Expire(ctx, key, 2*PresenceTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}
	return p.Announce(ctx, pollID)
}

// Leave removes a viewer and announces the new count.
func (p *Presence) Leave(ctx context.Context, pollID, viewerID string) error {
	if err := p.rdb.ZRem(ctx, p.keys.Presence(pollID), viewerID).Err(); err != nil {
		return err
	}
	return p.Announce(ctx, pollID)
}

// Announce publishes the current number of viewers.
func (p *Presence) Announce(ctx context.Context, pollID string) error {
	return presenceScript.Run(ctx, p.rdb, []string{p.keys.Presence(pollID)},
		time.Now().UnixMilli(), p.keys.Events(pollID)).Err()
}
