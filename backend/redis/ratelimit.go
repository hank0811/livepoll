package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// The first hit in a window sets the expiry. Doing both in one script avoids
// a counter that never expires if the server stops between the two commands.
var rateLimitScript = goredis.NewScript(`
local hits = redis.call('INCR', KEYS[1])
if hits == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {hits, redis.call('PTTL', KEYS[1])}
`)

type RateLimiter struct {
	rdb  *goredis.Client
	keys Keys
}

func NewRateLimiter(rdb *goredis.Client, keys Keys) *RateLimiter {
	return &RateLimiter{rdb: rdb, keys: keys}
}

// Allow counts a hit and reports whether it is within the limit. When it is
// not, retryAfter says how long until the window resets.
func (l *RateLimiter) Allow(ctx context.Context, bucket string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, err error) {
	res, err := rateLimitScript.Run(ctx, l.rdb, []string{l.keys.RateLimit(bucket)}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, err
	}
	return res[0] <= int64(limit), time.Duration(res[1]) * time.Millisecond, nil
}
