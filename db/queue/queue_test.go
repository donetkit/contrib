package queue_test

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/donetkit/contrib/db/queue/queue_delay"
	"github.com/donetkit/contrib/db/queue/queue_reliable"
	"github.com/donetkit/contrib/db/queue/queue_stream"
	"github.com/donetkit/contrib/db/redis"
)

func localCache(t *testing.T) *redis.Cache {
	srv := miniredis.RunT(t)
	port, err := strconv.Atoi(srv.Port())
	if err != nil {
		t.Fatal(err)
	}
	c := redis.New(redis.WithAddr(srv.Host()), redis.WithPort(port))
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestStreamBatch(t *testing.T) {
	c := localCache(t)
	q := queue_stream.New(c, "events", nil)
	if n := q.Adds([]any{"first", 42, map[string]int{"a": 1}, nil}); n != 3 {
		t.Fatal(n)
	}
	if q.Count() != 3 {
		t.Fatal("duplicate or missing writes")
	}
	rows := q.Take(3)
	if len(rows) != 3 || rows[0].Values["events"] != "first" || rows[1].Values["events"] != "42" {
		t.Fatal(rows)
	}
	if len(q.Take(1)) != 0 {
		t.Fatal("nonblocking read should be empty")
	}
}

func TestDelayedDelivery(t *testing.T) {
	c := localCache(t)
	q := queue_delay.New(c, "jobs:Delay", nil)
	q.Delay = 0
	if q.Adds("a", "b", "c") != 3 || q.Count() != 3 || len(q.Take(2)) != 2 {
		t.Fatal("wrong batch size")
	}
	q.Add("future", 3600)
	q.TransferAsync(t.Context())
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if got := c.RPop("jobs"); got != "" {
			if got != "c" || q.Count() != 1 {
				t.Fatal(got)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("due message did not arrive")
}

func TestReliableIsolationAndRecovery(t *testing.T) {
	c := localCache(t)
	q := queue_reliable.New(c, "jobs", nil)
	defer q.Close()
	other := queue_reliable.New(c, "other", nil)
	defer other.Close()
	q.Add("one")
	if v := q.TakeOne(-1); v != "one" {
		t.Fatal(v)
	}
	if n := q.Acknowledge("one", "missing"); n != 1 || q.Status.Acks != 1 || other.Status.Acks != 0 {
		t.Fatal(n)
	}
	status := queue_reliable.RedisQueueStatus{Key: "stale", LastActive: time.Now().Add(-time.Hour).UnixMilli()}
	if err := c.Set("jobs:Status:stale", status, time.Hour); err != nil {
		t.Fatal(err)
	}
	c.LPush("jobs:Ack:stale", "again")
	c.LPush("other:Ack:stale", "other")
	if q.RollbackAllAck() != 1 || c.RPop("jobs") != "again" || c.RPop("other:Ack:stale") != "other" {
		t.Fatal("recovery crossed queue boundaries")
	}
}

func TestReliableBodyReadAndRetry(t *testing.T) {
	c := localCache(t)
	q := queue_reliable.New(c, "jobs", nil)
	defer q.Close()
	q.Publish(map[string]any{"empty": ""}, 0)
	if got := q.Consume(func(v any) int64 {
		if v != "" {
			t.Error(v)
		}
		return 1
	}, -1); got != 1 {
		t.Error("empty body skipped")
	}
	c.LPush("wrong-type", "bad")
	q.Add("wrong-type")
	q.Consume(func(any) int64 { t.Error("unexpected callback"); return 1 }, -1)
	if got := q.TakeAck(); len(got) != 1 || got[0] != "wrong-type" {
		t.Error("read error discarded message", got)
	}
	q.Publish(map[string]any{"retry": "payload"}, 0)
	q.Consume(func(any) int64 { return 0 }, -1)
	if len(q.RollbackAck("jobs", q.AckKey)) != 1 {
		t.Error("failed handler acknowledged")
	}
	if got := q.Consume(func(v any) int64 {
		if v != "payload" {
			t.Error(v)
		}
		return 1
	}, -1); got != 1 {
		t.Error("retry failed")
	}
	q.Add("expired")
	q.Consume(func(any) int64 { t.Error("expired callback"); return 1 }, -1)
	if len(q.TakeAck()) != 0 {
		t.Error("expired message left pending")
	}
}

func TestStreamLastOffsetOnlyOnCreation(t *testing.T) {
	c := localCache(t)
	q := queue_stream.New(c, "events", nil)
	q.FromLastOffset = true
	q.Add("old")
	q.SetGroup("workers")
	id := q.Add("after creation")
	if rows := q.TakeOne(); len(rows) != 1 || rows[0].ID != id {
		t.Errorf("missed after creation: %v", rows)
	}
	id = q.Add("before restart")
	next := queue_stream.New(c, "events", nil)
	next.FromLastOffset = true
	next.SetGroup("workers")
	if rows := next.TakeOne(); len(rows) != 1 || rows[0].ID != id {
		t.Errorf("missed on restart: %v", rows)
	}
}

func TestStreamConcurrentCursor(t *testing.T) {
	q := queue_stream.New(localCache(t), "cursor", nil)
	for range 12 {
		q.Add("value")
	}
	ids := make(chan string, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			for _, msg := range q.TakeOne() {
				ids <- msg.ID
			}
		})
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 12 {
		t.Fatalf("got %d distinct messages", len(seen))
	}
}

func TestStreamCancellation(t *testing.T) {
	q := queue_stream.New(localCache(t), "empty", nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); q.TakeOneBlock(ctx, 0) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		q.Add("unblock")
		<-done
		t.Error("blocking read ignored cancellation")
	}
}

func TestDelayTimeoutAndAck(t *testing.T) {
	q := queue_delay.New(localCache(t), "scheduled", nil)
	if got := q.TakeOne(-1); got != "" {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan string, 1)
	go func() { done <- q.TakeOneBlock(ctx, 0) }()
	select {
	case <-done:
		t.Fatal("zero timeout returned early")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("wait ignored cancellation")
	}
	q.Add("due", 0)
	if got := q.TakeOneBlock(t.Context(), -1); got != "due" || q.Acknowledge(got) != 1 {
		t.Fatal("peek removed message")
	}
	q.Add("next", 0)
	if got := q.TakeOne(); got != "next" || q.Count() != 0 {
		t.Fatal("pop did not remove message")
	}
}

func TestCloseReliableInterruptsWait(t *testing.T) {
	c := localCache(t)
	q := queue_reliable.New(c, "waiting", nil)
	done := make(chan string, 1)
	go func() { done <- q.TakeOne() }()
	time.Sleep(50 * time.Millisecond)
	q.Close()
	select {
	case <-done:
	case <-time.After(2200 * time.Millisecond):
		c.LPush("waiting", "unblock")
		t.Fatal("close did not interrupt blocking read")
	}
}

func TestStreamReturnsClaimedMessages(t *testing.T) {
	q := queue_stream.New(localCache(t), "recovery", nil)
	q.RetryInterval = 0
	q.SetGroup("workers")
	id := q.Add("one")
	if got := q.ReadGroup("workers", "old-worker", 1); len(got) != 1 {
		t.Fatal(got)
	}
	if got := q.TakeOne(); len(got) != 1 || got[0].ID != id {
		t.Fatalf("claimed entry was not delivered: %v", got)
	}
	if q.Acknowledge(id) != 1 {
		t.Fatal("missing acknowledgement")
	}
}
