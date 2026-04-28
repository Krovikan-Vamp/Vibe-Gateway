package clipboard

import "sync"

// Cache holds the most recently transcribed text in memory.
type Cache struct {
	mu     sync.RWMutex
	latest string
}

// Set updates the cached latest transcript.
func (c *Cache) Set(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest = text
}

// Get returns the cached latest transcript.
func (c *Cache) Get() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest
}
