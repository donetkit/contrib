package memory

import (
	"context"
	"encoding/gob"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	icache "github.com/donetkit/contrib/utils/cache"
)

var _ icache.IMemoryCache = (*Cache)(nil)

type Cache struct {
	sync.Mutex

	defaultExpiration time.Duration
	items             map[string]*item
	janitor           *janitor
}

func (c *Cache) SetEX(key string, val interface{}, timeout time.Duration) error {
	return c.Set(key, val, timeout)
}

func (c *Cache) SetNX(key string, value interface{}, expiration time.Duration) bool {
	c.Lock()
	defer c.Unlock()
	if _, found := c.get(key); found {
		return false
	}
	c.set(key, value, expiration)
	return true
}

func (c *Cache) Exists(keys ...string) int64 {
	c.Lock()
	defer c.Unlock()
	var count int64
	for _, key := range keys {
		if _, ok := c.get(key); ok {
			count++
		}
	}
	return count
}

func (c *Cache) WithDB(db int) icache.IMemoryCache {
	return c
}

func (c *Cache) WithContext(ctx context.Context) icache.IMemoryCache {
	return c
}

// Get an item from the cache. Returns the item or nil, and a bool indicating
// whether the key was found.
func (c *Cache) Get(k string) interface{} {
	c.Lock()
	x, found := c.get(k)
	c.Unlock()
	if found {
		return x
	}
	return nil
}

// Get an item from the cache. Returns the item or nil, and a bool indicating
// whether the key was found.
func (c *Cache) GetString(k string) (string, error) {
	c.Lock()
	x, found := c.get(k)
	c.Unlock()
	if found {
		if val, ok := x.(string); ok {
			return val, nil
		}
		if b, ok := x.([]byte); ok {
			return string(b), nil
		}
		return "", fmt.Errorf("cache item %q is not a string", k)
	}
	return "", nil
}

// Add an item to the cache, replacing any existing item. If the duration is 0,
// the cache's default expiration time is used. If it is -1, the item never
// expires.
func (c *Cache) Set(key string, value interface{}, timeout time.Duration) error {
	c.Lock()
	c.set(key, value, timeout)
	c.Unlock()
	return nil
}

func (c *Cache) set(k string, x interface{}, d time.Duration) {
	var e *time.Time
	if d == 0 {
		d = c.defaultExpiration
	}
	if d > 0 {
		t := time.Now().Add(d)
		e = &t
	}
	c.items[k] = &item{
		Object:     x,
		Expiration: e,
	}
}

func (c *Cache) get(k string) (interface{}, bool) {
	item, found := c.items[k]
	if !found {
		return nil, false
	}
	if item.IsExist() {
		c.delete(k)
		return nil, false
	}
	return item.Object, true
}

func (c *Cache) IsExist(k string) bool { return c.Exists(k) > 0 }

// Delete an item from the cache. Does nothing if the key is not in the cache.
func (c *Cache) Delete(k ...string) int64 {
	c.Lock()
	defer c.Unlock()
	var count int64 = 0
	for _, val := range k {
		_, found := c.get(val)
		if !found {
			continue
		}
		c.delete(val)
		count++
	}

	return count
}

// Increment an item of type float32 or float64 by n. Returns an error if the
// item's value is not floating point, if it was not found, or if it is not
// possible to increment it by n. Pass a negative number to decrement the value.
func (c *Cache) IncrementFloat(k string, n float64) (float64, error) {
	c.Lock()
	defer c.Unlock()
	v, ok := c.get(k)
	if !ok {
		return n, ErrCacheMiss
	}
	switch val := v.(type) {
	case float32:
		result := val + float32(n)
		c.items[k].Object = result
		return float64(result), nil
	case float64:
		result := val + n
		c.items[k].Object = result
		return result, nil
	default:
		return n, fmt.Errorf("cache item %q is not a float", k)
	}
}

// Increment an item of type int, int8, int16, int32, int64, uintptr, uint,
// uint8, uint32, or int64 by n. Returns an error if the
// item's value is not an integer, if it was not found, or if it is not
// possible to increment it by n.
// Wraps around on overlow.
func (c *Cache) Increment(k string, n int64) (int64, error) {
	c.Lock()
	defer c.Unlock()
	v, found := c.items[k]
	if !found || v.IsExist() {
		return 0, ErrCacheMiss
	}
	switch v.Object.(type) {
	case int:
		v.Object = v.Object.(int) + int(n)
		return int64(v.Object.(int)), nil
	case int8:
		v.Object = v.Object.(int8) + int8(n)
		return int64(v.Object.(int8)), nil
	case int16:
		v.Object = v.Object.(int16) + int16(n)
		return int64(v.Object.(int16)), nil
	case int32:
		v.Object = v.Object.(int32) + int32(n)
		return int64(v.Object.(int32)), nil
	case int64:
		v.Object = v.Object.(int64) + int64(n)
		return int64(v.Object.(int64)), nil
	case uint:
		v.Object = v.Object.(uint) + uint(n)
		return int64(v.Object.(uint)), nil
	case uintptr:
		v.Object = v.Object.(uintptr) + uintptr(n)
		return int64(v.Object.(uintptr)), nil
	case uint8:
		v.Object = v.Object.(uint8) + uint8(n)
		return int64(v.Object.(uint8)), nil
	case uint16:
		v.Object = v.Object.(uint16) + uint16(n)
		return int64(v.Object.(uint16)), nil
	case uint32:
		v.Object = v.Object.(uint32) + uint32(n)
		return int64(v.Object.(uint32)), nil
	case uint64:
		v.Object = v.Object.(uint64) + uint64(n)
		return int64(v.Object.(uint64)), nil
	}
	return 0, fmt.Errorf("The value for %s is not an integer", k)
}

// Decrement an item of type int, int8, int16, int32, int64, uintptr, uint,
// uint8, uint32, or int64 by n. Returns an error if the
// item's value is not an integer, if it was not found, or if it is not
// possible to decrement it by n.
// Stops at 0 on underflow.
func (c *Cache) Decrement(k string, n int64) (int64, error) {
	c.Lock()
	defer c.Unlock()
	v, found := c.items[k]
	if !found || v.IsExist() {
		return 0, ErrCacheMiss
	}
	switch val := v.Object.(type) {
	case int:
		return decrement(v, val, n)
	case int8:
		return decrement(v, val, n)
	case int16:
		return decrement(v, val, n)
	case int32:
		return decrement(v, val, n)
	case int64:
		return decrement(v, val, n)
	case uint:
		return decrement(v, val, n)
	case uintptr:
		return decrement(v, val, n)
	case uint8:
		return decrement(v, val, n)
	case uint16:
		return decrement(v, val, n)
	case uint32:
		return decrement(v, val, n)
	case uint64:
		return decrement(v, val, n)
	}
	return 0, fmt.Errorf("The value for %s is not an integer", k)
}

func (c *Cache) delete(k string) {
	delete(c.items, k)
}

// Delete all expired items from the cache.
func (c *Cache) DeleteExpired() {
	c.Lock()
	for k, v := range c.items {
		if v.IsExist() {
			c.delete(k)
		}
	}
	c.Unlock()
}

// Write the cache's items (using Gob) to an io.Writer.
func (c *Cache) Save(w io.Writer) (err error) {
	enc := gob.NewEncoder(w)

	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("Error registering item types with Gob library")
		}
	}()
	// Snapshot under the lock, then release it before calling user codecs or I/O.
	c.Lock()
	items := make(map[string]*item, len(c.items))
	for k, v := range c.items {
		if !v.IsExist() {
			snapshot := *v
			items[k] = &snapshot
		}
	}
	c.Unlock()
	for _, v := range items {
		if v.Object != nil {
			gob.Register(v.Object)
		}
	}
	err = enc.Encode(items)
	return
}

// Save the cache's items to the given filename, creating the file if it
// doesn't exist, and overwriting it if it does.
func (c *Cache) SaveFile(fname string) error {
	// Finish the snapshot in the same directory before replacing the last good one.
	fp, err := os.CreateTemp(filepath.Dir(fname), ".cache-*")
	if err != nil {
		return err
	}
	name := fp.Name()
	defer os.Remove(name)
	if current, statErr := os.Stat(fname); statErr == nil {
		err = fp.Chmod(current.Mode().Perm())
	} else if !os.IsNotExist(statErr) {
		err = statErr
	}
	if err == nil {
		err = c.Save(fp)
	}
	if closeErr := fp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, fname)
}

// Add (Gob-serialized) cache items from an io.Reader, excluding any items with
// keys that already exist in the current cache.
func (c *Cache) Load(r io.Reader) error {
	dec := gob.NewDecoder(r)
	items := map[string]*item{}
	err := dec.Decode(&items)
	if err == nil {
		c.Lock()
		defer c.Unlock()
		for k, v := range items {
			if v == nil || v.IsExist() {
				continue
			}
			_, found := c.get(k)
			if !found {
				c.items[k] = v
			}
		}
	}
	return err
}

// Load and add cache items from the given filename, excluding any items with
// keys that already exist in the current cache.
func (c *Cache) LoadFile(fname string) error {
	fp, err := os.Open(fname)
	if err != nil {
		return err
	}
	err = c.Load(fp)
	if err != nil {
		fp.Close()
		return err
	}
	return fp.Close()
}

// Delete all items from the cache.
func (c *Cache) Flush() {
	c.Lock()
	c.items = map[string]*item{}
	c.Unlock()
}

// Compare at full precision before narrowing to the stored counter type.
func decrement[T int | int8 | int16 | int32 | int64 | uint | uint8 | uint16 | uint32 | uint64 | uintptr](v *item, val T, n int64) (int64, error) {
	if n >= 0 && (val <= 0 || uint64(val) <= uint64(n)) {
		val = 0
	} else {
		val -= T(n)
	}
	v.Object = val
	return int64(val), nil
}
