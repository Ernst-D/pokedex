package pokecache

import (
	"sync"
	"time"
)

type cacheEntry struct {
	createdAt time.Time
	val       []byte
}

type Cache struct {
	mu      sync.Mutex
	entries map[string][]cacheEntry
}

func NewCache() *Cache {
	return &Cache{
		entries: make(map[string][]cacheEntry),
	}
}

func (c *Cache) Add(key string, val []cacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = val
}

func (c *Cache) Get(key string) ([]cacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	val, ok := c.entries[key]
	return val, ok
}
