package maps

import (
	"sync"
	"time"
)

// ttlCache keeps answers in memory for a short time. It holds at most max entries; when full,
// expired entries go first, then everything (a simple reset is fine for a few-minute cache).
type ttlCache struct {
	mu      sync.Mutex
	max     int
	entries map[string]cacheEntry
}

type cacheEntry struct {
	val     any
	expires time.Time
}

func newTTLCache(max int) *ttlCache {
	return &ttlCache{max: max, entries: make(map[string]cacheEntry)}
}

func (c *ttlCache) get(key string, now time.Time) (any, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !now.Before(e.expires) {
		delete(c.entries, key)
		return nil, false
	}
	return e.val, true
}

func (c *ttlCache) put(key string, val any, expires time.Time) {
	if c == nil || val == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[key]; !ok && len(c.entries) >= c.max {
		now := time.Now()
		for k, e := range c.entries {
			if !now.Before(e.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.max {
			c.entries = make(map[string]cacheEntry)
		}
	}
	c.entries[key] = cacheEntry{val: val, expires: expires}
}

// dailyLimit caps Google calls per day (India time), so a bug or misuse can't run up the bill.
// It is per server process; Google's own quota caps are the hard stop.
type dailyLimit struct {
	mu    sync.Mutex
	max   int
	day   string
	count int
}

var ist = time.FixedZone("IST", 5*3600+1800)

func newDailyLimit(max int) *dailyLimit { return &dailyLimit{max: max} }

func (d *dailyLimit) take(now time.Time) bool {
	if d == nil || d.max <= 0 {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if day := now.In(ist).Format("2006-01-02"); day != d.day {
		d.day, d.count = day, 0
	}
	if d.count >= d.max {
		return false
	}
	d.count++
	return true
}
