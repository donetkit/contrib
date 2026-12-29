package redis

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func testCache(t testing.TB) *Cache {
	t.Helper()
	srv := miniredis.RunT(t)
	port, err := strconv.Atoi(srv.Port())
	if err != nil {
		t.Fatal(err)
	}
	c := New(WithAddr(srv.Host()), WithPort(port), WithDB(2))
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c
}

func TestCacheGet(t *testing.T) {
	c := testCache(t)
	other := testCache(t)
	if c.Get("test") != nil {
		t.Fatal("expected a cache miss")
	}
	if err := c.Set("test", "value", 0); err != nil {
		t.Fatal(err)
	}
	if c.WithDB(2).Get("test") != "value" || other.WithDB(2).Get("test") != nil {
		t.Fatal("client instances must be independent")
	}
	if err := c.WithDB(0).Set("test", "second", 0); err != nil {
		t.Fatal(err)
	}
	c.WithDB(0).Flush()
	if c.Get("test") != "value" || c.WithDB(0).Get("test") != nil {
		t.Fatal("flush should affect only the selected DB")
	}
	if c.Delete("test") != 1 || c.Get("test") != nil {
		t.Fatal("delete failed")
	}
}

func TestContextAndLock(t *testing.T) {
	c := testCache(t)
	ctx, cancel := context.WithCancel(t.Context())
	scoped := c.WithContext(ctx)
	cancel()
	if err := scoped.Set("k", "v", 0); err == nil {
		t.Fatal("expected cancellation")
	}
	code, err := c.GetLock("lock", time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if c.ReleaseLock("lock", "other") || !c.ReleaseLock("lock", code) || c.ReleaseLock("lock", code) {
		t.Fatal("lock ownership mismatch")
	}
}

func BenchmarkCacheGet(b *testing.B) {
	c := testCache(b)
	if err := c.Set("test", "value", 0); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		c.Get("test")
	}
}

func TestDecodeTypes(t *testing.T) {
	type label string
	var text label
	if err := Unmarshal([]byte("123"), &text); err != nil || text != "123" {
		t.Fatal(text, err)
	}
	var n uint8
	if err := Unmarshal([]byte("256"), &n); err == nil {
		t.Fatal("expected range error")
	}
}

func TestCloseAndConcurrentViews(t *testing.T) {
	c := testCache(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			view := c.WithDB(i).WithContext(t.Context())
			if err := view.Set("shared", strconv.Itoa(i), 0); err != nil {
				t.Error(err)
			}
			if v, err := view.GetString("shared"); err != nil || v != strconv.Itoa(i) {
				t.Error(v, err)
			}
		})
	}
	wg.Wait()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.WithDB(11).Set("key", "value", 0); err == nil {
		t.Error("reopened closed client")
	}
}
