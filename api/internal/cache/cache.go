// Package cache provides a thin Redis L1 + per-process LRU L0.
package cache

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	rdb *redis.Client
	ttl time.Duration

	mu sync.RWMutex
	l0 map[string]l0Entry
}

type l0Entry struct {
	value   []byte
	expires time.Time
}

func New(addr string, ttl time.Duration) *Cache {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	return &Cache{rdb: rdb, ttl: ttl, l0: make(map[string]l0Entry)}
}

// GetOrSet returns the cached value for key. On miss it calls loader, caches
// the result, and returns it.
func GetOrSet[T any](ctx context.Context, c *Cache, key string, loader func(context.Context) (T, error)) (T, error) {
	var zero T
	if v, ok := c.l0Get(key); ok {
		var out T
		if err := json.Unmarshal(v, &out); err == nil {
			return out, nil
		}
	}
	if c.rdb != nil {
		if v, err := c.rdb.Get(ctx, key).Bytes(); err == nil {
			c.l0Put(key, v)
			var out T
			if err := json.Unmarshal(v, &out); err == nil {
				return out, nil
			}
		}
	}
	val, err := loader(ctx)
	if err != nil {
		return zero, err
	}
	b, err := json.Marshal(val)
	if err != nil {
		return val, nil
	}
	c.l0Put(key, b)
	if c.rdb != nil {
		_ = c.rdb.Set(ctx, key, b, c.ttl).Err()
	}
	return val, nil
}

func (c *Cache) l0Get(key string) ([]byte, bool) {
	c.mu.RLock()
	e, ok := c.l0[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.value, true
}
func (c *Cache) l0Put(key string, v []byte) {
	c.mu.Lock()
	if len(c.l0) > 4096 {
		c.l0 = make(map[string]l0Entry, 1024)
	}
	c.l0[key] = l0Entry{value: v, expires: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}
