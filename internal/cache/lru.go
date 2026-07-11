package cache

import (
	"fmt"

	lru "github.com/hashicorp/golang-lru/v2"
)

// LRUCache implements Cache using an in-memory LRU eviction policy.
//
// Thread safety: golang-lru/v2's Cache is internally protected by a sync.Mutex
// so LRUCache needs no additional locking. All exported methods are safe for
// concurrent use without caller coordination.
type LRUCache struct {
	inner *lru.Cache[string, any]
}

// NewLRUCache creates an LRU cache that holds at most size entries before
// evicting the least-recently-used item. Returns an error if size <= 0.
func NewLRUCache(size int) (*LRUCache, error) {
	if size <= 0 {
		return nil, fmt.Errorf("lru cache size must be positive, got %d", size)
	}
	inner, err := lru.New[string, any](size)
	if err != nil {
		return nil, err
	}
	return &LRUCache{inner: inner}, nil
}

// Get implements Cache.Get.
func (c *LRUCache) Get(key string) (value any, ok bool) {
	return c.inner.Get(key)
}

// Set implements Cache.Set.
func (c *LRUCache) Set(key string, value any) {
	c.inner.Add(key, value)
}

// Delete implements Cache.Delete.
func (c *LRUCache) Delete(key string) {
	c.inner.Remove(key)
}
