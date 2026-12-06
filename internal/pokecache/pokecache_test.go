package pokecache

import (
	"bytes"
	"testing"
	"time"
)

func TestAddAndGet(t *testing.T) {
	cache := NewCache(5 * time.Millisecond)

	key := "https://pokeapi.co/api/v2/location"
	val := []byte("location data")

	cache.Add(key, val)

	got, ok := cache.Get(key)
	if !ok {
		t.Fatalf("expected key %q to exist in cache", key)
	}
	if !bytes.Equal(got, val) {
		t.Errorf("got %q, want %q", got, val)
	}
}

func TestGetMissingKey(t *testing.T) {
	cache := NewCache(5 * time.Millisecond)

	got, ok := cache.Get("missing-key")
	if ok {
		t.Error("expected ok to be false for missing key")
	}
	if got != nil {
		t.Errorf("expected nil value for missing key, got %q", got)
	}
}

func TestAddReplacesExistingValue(t *testing.T) {
	cache := NewCache(5 * time.Millisecond)

	key := "https://pokeapi.co/api/v2/location"
	first := []byte("first")
	second := []byte("second")

	cache.Add(key, first)
	cache.Add(key, second)

	got, ok := cache.Get(key)
	if !ok {
		t.Fatal("expected key to exist in cache")
	}
	if !bytes.Equal(got, second) {
		t.Errorf("expected value to be replaced, got %q, want %q", got, second)
	}
	if bytes.Equal(got, first) {
		t.Error("old value was not replaced")
	}
}

func TestKeysDoNotOverwriteEachOther(t *testing.T) {
	cache := NewCache(5 * time.Millisecond)

	key1 := "key-one"
	key2 := "key-two"
	val1 := []byte("value one")
	val2 := []byte("value two")

	cache.Add(key1, val1)
	cache.Add(key2, val2)

	got1, ok1 := cache.Get(key1)
	if !ok1 || !bytes.Equal(got1, val1) {
		t.Errorf("key %q: got %q (ok=%v), want %q", key1, got1, ok1, val1)
	}

	got2, ok2 := cache.Get(key2)
	if !ok2 || !bytes.Equal(got2, val2) {
		t.Errorf("key %q: got %q (ok=%v), want %q", key2, got2, ok2, val2)
	}
}

func TestConcurrentAccess(t *testing.T) {
	cache := NewCache(5 * time.Millisecond)

	go func() {
		for i := 0; i < 100; i++ {
			cache.Add("key", []byte("value"))
		}
	}()

	go func() {
		for i := 0; i < 100; i++ {
			cache.Get("key")
		}
	}()

	time.Sleep(50 * time.Millisecond)
}
