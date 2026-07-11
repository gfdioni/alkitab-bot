package cache

import (
	"testing"
)

// ----- unit tests -----

func TestLRUCache_GetSet(t *testing.T) {
	c, err := NewLRUCache(10)
	if err != nil {
		t.Fatalf("NewLRUCache(10) unexpected error: %v", err)
	}

	// missing key
	if _, ok := c.Get("missing"); ok {
		t.Error("expected false for missing key")
	}

	// set then get
	c.Set("a", 1)
	v, ok := c.Get("a")
	if !ok {
		t.Fatal("expected ok for existing key")
	}
	if v != 1 {
		t.Fatalf("expected 1, got %v", v)
	}

	// overwrite
	c.Set("a", 2)
	v, ok = c.Get("a")
	if !ok {
		t.Fatal("expected ok after overwrite")
	}
	if v != 2 {
		t.Fatalf("expected 2, got %v", v)
	}
}

func TestLRUCache_Delete(t *testing.T) {
	c, err := NewLRUCache(10)
	if err != nil {
		t.Fatalf("NewLRUCache(10) unexpected error: %v", err)
	}

	c.Set("a", 1)
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Error("expected false after delete")
	}

	// delete absent key should not panic
	c.Delete("nonexistent")
}

func TestLRUCache_Eviction(t *testing.T) {
	c, err := NewLRUCache(3)
	if err != nil {
		t.Fatalf("NewLRUCache(3) unexpected error: %v", err)
	}

	// fill to capacity
	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)

	// add fourth — evicts least recently used ("a", inserted first, never accessed)
	c.Set("d", 4)

	if _, ok := c.Get("a"); ok {
		t.Error("expected 'a' to be evicted (oldest, never re-accessed)")
	}

	// remaining entries should be present
	for _, k := range []string{"b", "c", "d"} {
		if _, ok := c.Get(k); !ok {
			t.Errorf("expected '%s' to survive eviction", k)
		}
	}
}

func TestLRUCache_Eviction_AccessOrder(t *testing.T) {
	c, err := NewLRUCache(2)
	if err != nil {
		t.Fatalf("NewLRUCache(2) unexpected error: %v", err)
	}

	c.Set("a", 1)
	c.Set("b", 2)

	// access "a" to make it recently used
	c.Get("a")

	// add "c" — should evict "b" (least recently used)
	c.Set("c", 3)

	if _, ok := c.Get("b"); ok {
		t.Error("expected 'b' to be evicted ('a' was recently accessed)")
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("expected 'a' to survive ('a' was recently accessed)")
	}
	if _, ok := c.Get("c"); !ok {
		t.Error("expected 'c' to survive")
	}
}

func TestLRUCache_SizeZero(t *testing.T) {
	_, err := NewLRUCache(0)
	if err == nil {
		t.Fatal("expected error for size=0")
	}
}

func TestLRUCache_SizeNegative(t *testing.T) {
	_, err := NewLRUCache(-5)
	if err == nil {
		t.Fatal("expected error for negative size")
	}
}

func TestLRUCache_NilValue(t *testing.T) {
	c, err := NewLRUCache(5)
	if err != nil {
		t.Fatalf("NewLRUCache(5) unexpected error: %v", err)
	}

	c.Set("nilval", nil)
	v, ok := c.Get("nilval")
	if !ok {
		t.Error("expected ok for nil value entry")
	}
	if v != nil {
		t.Errorf("expected nil, got %v", v)
	}
}

// ----- benchmarks -----

func BenchmarkCacheGet(b *testing.B) {
	c, err := NewLRUCache(1000)
	if err != nil {
		b.Fatalf("NewLRUCache(1000): %v", err)
	}
	c.Set("key", "value")

	b.ResetTimer()
	for range b.N {
		c.Get("key")
	}
}

func BenchmarkCacheSet(b *testing.B) {
	c, err := NewLRUCache(b.N)
	if err != nil {
		b.Fatalf("NewLRUCache(%d): %v", b.N, err)
	}

	b.ResetTimer()
	for i := range b.N {
		c.Set(string(rune(i)), i)
	}
}
