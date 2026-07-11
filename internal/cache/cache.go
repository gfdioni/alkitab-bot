// Package cache defines the Cache interface for BibleBot ID.
//
// The interface exists so an alternative backend (e.g., Redis) can be swapped
// in later without changing callers. Only the LRU implementation is built now.
//
// Recommended key naming convention for the five cache use-cases in the spec:
//
//	parsed reference: "ref:<input>"          (e.g. "ref:Yohanes 3:16")
//	verse lookup:     "verse:<version>:<bookID>:<ch>:<v>"     (e.g. "verse:tb:43:3:16")
//	chapter lookup:   "chapter:<version>:<bookID>:<ch>"       (e.g. "chapter:tb:43:3")
//	search results:   "search:<version>:<query>:<limit>"      (e.g. "search:tb:kasih:10")
//	alias lookup:     "alias:<input>"    (e.g. "alias:1kor")
//
// Keying is string concatenation — the service layer handles it; this package
// only provides the storage primitive.
package cache

// Cache is a key-value store abstraction backed by any caching backend.
//
// The interface intentionally mirrors a minimal hash-map: Get, Set, Delete.
// Implementations must be safe for concurrent use.
type Cache interface {
	// Get retrieves the value for key. The boolean is false when the key is
	// absent or has expired (if the implementation supports TTL).
	Get(key string) (value any, ok bool)

	// Set stores value under key, replacing any existing entry.
	Set(key string, value any)

	// Delete removes the entry for key. No-op if the key does not exist.
	Delete(key string)
}
