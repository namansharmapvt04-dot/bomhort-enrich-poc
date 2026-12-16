package enrich

import (
	"sync"
	"time"
)

// TTLs: definite negatives expire sooner than positives, so a wrong "not found" heals on its own.
type TTLs struct {
	Positive time.Duration
	Negative time.Duration
}

// DefaultTTLs mirror a daily refresh for positives and a few hours for negatives.
var DefaultTTLs = TTLs{Positive: 24 * time.Hour, Negative: 3 * time.Hour}

// Cache keeps definite facts only. Transient failures are never stored.
type Cache struct {
	mu    sync.Mutex
	items map[string]Fact
	ttl   TTLs
	now   func() time.Time
}

func NewCache(ttl TTLs, now func() time.Time) *Cache {
	if now == nil {
		now = time.Now
	}
	return &Cache{items: map[string]Fact{}, ttl: ttl, now: now}
}

func key(signal, purl string) string { return signal + "|" + purl }

// Put stores a fact if it is definite and returns whether it was stored.
func (c *Cache) Put(f Fact) bool {
	if !f.Definite() {
		return false
	}
	ttl := c.ttl.Positive
	if f.Value == "" {
		ttl = c.ttl.Negative
	}
	f.ExpiresAt = c.now().Add(ttl)
	c.mu.Lock()
	c.items[key(f.Signal, f.PURL)] = f
	c.mu.Unlock()
	return true
}

// Get returns a cached fact that has not expired.
func (c *Cache) Get(signal, purl string) (Fact, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.items[key(signal, purl)]
	if !ok || !c.now().Before(f.ExpiresAt) {
		return Fact{}, false
	}
	return f, true
}

// Len is the number of stored entries, expired or not.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}
