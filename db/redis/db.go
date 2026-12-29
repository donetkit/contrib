package redis

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"

	"github.com/redis/go-redis/v9"
)

type dbKey struct{}

// Each New call owns its clients. Views share the pool, never the request context.
type clientPool struct {
	mu      sync.Mutex
	clients map[int]*redis.Client
	closed  bool
}

type Cache struct {
	db     int
	ctx    context.Context
	client *redis.Client
	config *config
	pool   *clientPool
}

func newConfig(opts []Option) *config {
	cfg := &config{ctx: context.Background(), addr: "127.0.0.1", port: 6379}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}

func New(opts ...Option) *Cache {
	cfg := newConfig(opts)
	c := &Cache{config: cfg, ctx: cfg.ctx, pool: &clientPool{clients: make(map[int]*redis.Client)}}
	return c.view(cfg.db)
}

func (c *Cache) view(db int) *Cache {
	if db < 0 {
		db = 0
	}
	if c.db == db && c.client != nil {
		return c
	}
	p := c.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	client := p.clients[db]
	if client == nil {
		if p.closed {
			// Reuse a closed client so no view can reopen a closed pool.
			client = c.client
		} else {
			client = c.config.newClient(db)
			p.clients[db] = client
		}
	}
	return &Cache{db: db, ctx: context.WithValue(c.ctx, dbKey{}, db), config: c.config, client: client, pool: p}
}

// Close releases the clients of this cache and all its views.
func (c *Cache) Close() error {
	p := c.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	var err error
	for _, client := range p.clients {
		err = errors.Join(err, client.Close())
	}
	return err
}

func (c *config) newClient(db int) *redis.Client {
	addr := net.JoinHostPort(c.addr, strconv.Itoa(c.port))
	client := redis.NewClient(&redis.Options{Addr: addr, Password: c.password, DB: db, ContextTimeoutEnabled: true})
	if c.tracer != nil || c.logger != nil {
		client.AddHook(newTracingHook(c.logger, c.tracer, c.attrs))
	}
	return client
}

func NewRedisClient(opts ...Option) *redis.Client {
	c := newConfig(opts)
	return c.newClient(c.db)
}
