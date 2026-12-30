package linear

import (
	"strings"
	"sync"
	"time"
)

// lookupCache remembers what names stand for, so that a repeated lookup does
// not ask Linear again. Names ignore upper and lower case. It is safe for
// concurrent use.
type lookupCache[T any] struct {
	mu      sync.Mutex
	entries map[string]cacheEntry[T]
	ttl     time.Duration
}

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

func newLookupCache[T any](ttl time.Duration) *lookupCache[T] {
	return &lookupCache[T]{entries: make(map[string]cacheEntry[T]), ttl: ttl}
}

// get returns the value of a name, unless it is unknown or too old
func (c *lookupCache[T]) get(name string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := strings.ToLower(name)
	entry, found := c.entries[key]
	if found && time.Now().After(entry.expiresAt) {
		delete(c.entries, key)
		found = false
	}
	if !found {
		var none T
		return none, false
	}
	return entry.value, true
}

func (c *lookupCache[T]) set(name string, value T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[strings.ToLower(name)] = cacheEntry[T]{value: value, expiresAt: time.Now().Add(c.ttl)}
}
