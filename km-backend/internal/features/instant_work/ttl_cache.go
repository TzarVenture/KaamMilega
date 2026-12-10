package instant_work

import (
	"sync"
	"time"
)

// ttlCache remembers values for a short time, so the app's frequent polls (every few seconds)
// don't repeat slow work: Google drive times and the worker card. A nil value can be stored too,
// to remember that Google failed and not wait on it again at every poll. The zero value is ready
// to use. It is per server and is cleared when it grows past maxCached.
type ttlCache[K comparable, V any] struct {
	mu    sync.Mutex
	items map[K]cached[V]
}

type cached[V any] struct {
	value V
	at    time.Time
}

const maxCached = 5000

// get returns the value stored for key less than ttl before now
func (c *ttlCache[K, V]) get(key K, now time.Time, ttl time.Duration) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	it, ok := c.items[key]
	if !ok || now.Sub(it.at) >= ttl {
		var zero V
		return zero, false
	}
	return it.value, true
}

func (c *ttlCache[K, V]) put(key K, value V, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil || len(c.items) >= maxCached {
		c.items = make(map[K]cached[V])
	}
	c.items[key] = cached[V]{value: value, at: now}
}
