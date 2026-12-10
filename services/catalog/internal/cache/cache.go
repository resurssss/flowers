// Package cache is the Redis of the shop window (board, lecture 5: cache-aside).
// Redis is not the source of truth: every value has a TTL and is dropped on
// catalog.item_changed. Short timeouts, so a slow or dead Redis does not slow
// down the shop window: the service then reads the database.
package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis implements app.Cache.
type Redis struct {
	c *redis.Client
}

// New connects lazily: Redis may start later or go away, the service still works.
func New(addr string) *Redis {
	return &Redis{c: redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  300 * time.Millisecond,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
		MaxRetries:   -1, // no retries: a dead Redis must cost one short timeout
	})}
}

func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	b, err := r.c.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

func (r *Redis) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return r.c.Set(ctx, key, val, ttl).Err()
}

func (r *Redis) Delete(ctx context.Context, keys ...string) error {
	return r.c.Del(ctx, keys...).Err()
}

// Close closes the connections (graceful shutdown).
func (r *Redis) Close() error { return r.c.Close() }
