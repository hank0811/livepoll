// Package redis holds everything LivePoll does with Redis: live counters,
// Pub/Sub event distribution, viewer presence and rate limiting.
package redis

import (
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// NewClient builds a client with short timeouts. Redis sits in the request
// path, so when it is down a request should fall back quickly, not hang.
// It does not connect yet: the server can start before Redis is reachable.
func NewClient(url string) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(url)
	if err != nil {
		// The parser's error quotes the URL, which contains the password.
		return nil, errors.New("REDIS_URL is not a valid redis:// or rediss:// URL (special characters in the password must be percent-encoded)")
	}
	opts.DialTimeout = 2 * time.Second
	opts.ReadTimeout = 2 * time.Second
	opts.WriteTimeout = 2 * time.Second
	opts.PoolTimeout = 3 * time.Second
	opts.MaxRetries = 1
	opts.PoolSize = 20
	return goredis.NewClient(opts), nil
}

// Keys builds every key and channel name in one place.
type Keys struct{ Prefix string }

func (k Keys) Tally(pollID string) string     { return k.Prefix + ":poll:" + pollID + ":tally" }
func (k Keys) Presence(pollID string) string  { return k.Prefix + ":poll:" + pollID + ":viewers" }
func (k Keys) Events(pollID string) string    { return k.Prefix + ":poll:" + pollID + ":events" }
func (k Keys) RateLimit(bucket string) string { return k.Prefix + ":rate:" + bucket }
