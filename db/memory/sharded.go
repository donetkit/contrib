package memory

import (
	"context"
	"hash/fnv"
	"runtime"
	"time"
	"weak"

	icache "github.com/donetkit/contrib/utils/cache"
)

// Keep only a weak reference while the cleanup goroutine waits for a tick.
func startJanitor[T any](target *T, interval time.Duration, clean func(*T)) *janitor {
	j := &janitor{stop: make(chan struct{})}
	ref := weak.Make(target)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				obj := ref.Value()
				if obj == nil {
					return
				}
				clean(obj)
			case <-j.stop:
				return
			}
		}
	}()
	return j
}

func (j *janitor) close() {
	if j != nil {
		j.once.Do(func() { close(j.stop) })
	}
}

// Close stops background cleanup. Lazy expiration still works.
func (c *Cache) Close()         { c.janitor.close() }
func (sc *ShardedCache) Close() { sc.janitor.close() }

func newCache(de time.Duration) *Cache {
	if de == 0 {
		de = -1
	}
	c := &Cache{
		defaultExpiration: de,
		items:             map[string]*item{},
	}
	return c
}

// Return a new cache with a given default expiration duration and cleanup
// interval. If the expiration duration is less than 1, the items in the cache
// never expire (by default), and must be deleted manually. If the cleanup
// interval is less than one, expired items are not deleted from the cache
// before their next lookup or before calling DeleteExpired.
func New(opts ...Option) *Cache {
	cfg := &config{
		ctx: context.TODO(),
	}
	for _, opt := range opts {
		opt(cfg)
	}
	c := newCache(cfg.defaultExpiration)
	if cfg.cleanupInterval > 0 {
		c.janitor = startJanitor(c, cfg.cleanupInterval, (*Cache).DeleteExpired)
		runtime.AddCleanup(c, (*janitor).close, c.janitor)
	}
	return c
}

type ShardedCache struct {
	m       uint32
	cs      []*Cache
	janitor *janitor
}

func (sc *ShardedCache) bucket(k string) *Cache {
	h := fnv.New32()
	h.Write([]byte(k))
	n := h.Sum32()
	return sc.cs[n%sc.m]
}

func (sc *ShardedCache) WithDB(db int) icache.IMemoryCache {
	return sc
}
func (sc *ShardedCache) WithContext(ctx context.Context) icache.IMemoryCache {
	return sc
}
func (sc *ShardedCache) Get(key string) interface{} {
	return sc.bucket(key).Get(key)
}
func (sc *ShardedCache) GetString(key string) (string, error) {
	return sc.bucket(key).GetString(key)
}
func (sc *ShardedCache) Set(key string, val interface{}, timeout time.Duration) error {
	return sc.bucket(key).Set(key, val, timeout)
}
func (sc *ShardedCache) IsExist(key string) bool {
	return sc.bucket(key).IsExist(key)
}
func (sc *ShardedCache) Delete(keys ...string) int64 {
	var n int64
	for _, k := range keys {
		n += sc.bucket(k).Delete(k)
	}
	return n
}
func (sc *ShardedCache) SetNX(k string, v any, ttl time.Duration) bool {
	return sc.bucket(k).SetNX(k, v, ttl)
}
func (sc *ShardedCache) SetEX(k string, v any, ttl time.Duration) error {
	return sc.bucket(k).SetEX(k, v, ttl)
}
func (sc *ShardedCache) Exists(keys ...string) int64 {
	var n int64
	for _, k := range keys {
		n += sc.bucket(k).Exists(k)
	}
	return n
}

func (sc *ShardedCache) Increment(key string, val int64) (int64, error) {
	return sc.bucket(key).Increment(key, val)
}
func (sc *ShardedCache) IncrementFloat(key string, val float64) (float64, error) {
	return sc.bucket(key).IncrementFloat(key, val)
}
func (sc *ShardedCache) Decrement(key string, val int64) (int64, error) {
	return sc.bucket(key).Decrement(key, val)
}

func (sc *ShardedCache) DeleteExpired() {
	for _, v := range sc.cs {
		v.DeleteExpired()
	}
}

func (sc *ShardedCache) Flush() {
	for _, v := range sc.cs {
		v.Flush()
	}
}

func newShardedCache(n int, de time.Duration) *ShardedCache {
	n = max(1, n)
	sc := &ShardedCache{
		m:  uint32(n),
		cs: make([]*Cache, n),
	}
	for i := 0; i < n; i++ {
		c := &Cache{
			defaultExpiration: de,
			items:             map[string]*item{},
		}
		sc.cs[i] = c
	}
	return sc
}

func unexportedNewSharded(shards int, defaultExpiration, cleanupInterval time.Duration) *ShardedCache {
	if defaultExpiration == 0 {
		defaultExpiration = -1
	}
	sc := newShardedCache(shards, defaultExpiration)
	if cleanupInterval > 0 {
		sc.janitor = startJanitor(sc, cleanupInterval, (*ShardedCache).DeleteExpired)
		runtime.AddCleanup(sc, (*janitor).close, sc.janitor)
	}
	return sc
}
