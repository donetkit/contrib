package queue_delay

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/donetkit/contrib-log/glog"
	"github.com/donetkit/contrib/utils/cache"
)

type RedisDelayQueue struct {
	ctx                         context.Context   // Context
	DB                          int               // redis DB 默认为 0
	key                         string            // 消息队列key
	Topic                       string            // 消息队列主题
	ThrowOnFailure              bool              // 失败时抛出异常。默认false
	RetryTimesWhenSendFailed    int               // 发送消息失败时的重试次数。默认3次
	RetryIntervalWhenSendFailed int               // 重试间隔。默认1000ms
	TransferInterval            int64             // 转移延迟消息到主队列的间隔。默认10s
	Delay                       int64             // 默认延迟时间。默认60秒
	logger                      glog.ILoggerEntry // logger
	client                      cache.ICache      // cache client
}

func New(client cache.ICache, key string, logger glog.ILogger) *RedisDelayQueue {
	if logger == nil {
		logger = glog.New()
	}
	return &RedisDelayQueue{
		RetryTimesWhenSendFailed:    3,
		RetryIntervalWhenSendFailed: 1000,
		logger:                      logger.WithField("MQ_REDIS_DELAY", "MQ_REDIS_DELAY"),
		key:                         key,
		TransferInterval:            10,
		Delay:                       60,
		Topic:                       key,
		client:                      client,
		ctx:                         context.Background(),
	}
}

// Count 个数
func (r *RedisDelayQueue) Count() int64 {
	client := r.client.WithDB(r.DB).WithContext(r.ctx)
	if z, ok := client.(interface{ ZCard(string) int64 }); ok {
		return z.ZCard(r.key)
	}
	return int64(len(client.ZRangeByScore(r.key, 0, 1<<63-1, 0, 0)))
}

// IsEmpty 集合是否为空
func (r *RedisDelayQueue) IsEmpty() bool {
	return r.Count() == 0

}

// Add 添加延迟消息
func (r *RedisDelayQueue) Add(value interface{}, delay int64) int64 {
	if value == nil {
		return 0
	}
	var target = time.Now().Unix() + delay
	var rs int64
	for i := 0; i < r.RetryTimesWhenSendFailed; i++ {
		// 添加到有序集合的成员数量，不包括已经存在更新分数的成员
		rs = r.client.WithDB(r.DB).WithContext(r.ctx).ZAdd(r.key, float64(target), value)
		if rs >= 0 {
			return rs
		}

		r.logger.Debug(fmt.Sprintf("发布到队列[%s]失败！", r.Topic))

		if i+1 < r.RetryTimesWhenSendFailed {
			time.Sleep(time.Duration(r.RetryIntervalWhenSendFailed) * time.Millisecond)
		}
	}
	return rs

}

// Adds 批量生产
func (r *RedisDelayQueue) Adds(values ...interface{}) int64 {
	if values == nil || len(values) == 0 {
		return 0
	}

	var target = time.Now().Unix() + r.Delay

	var rs int64
	for i := 0; i < r.RetryTimesWhenSendFailed; i++ {
		// 添加到有序集合的成员数量，不包括已经存在更新分数的成员
		rs = r.client.WithDB(r.DB).WithContext(r.ctx).ZAdd(r.key, float64(target), values...)
		if rs >= 0 {
			return rs
		}

		r.logger.Debug(fmt.Sprintf("发布到队列[%s]失败！", r.Topic))

		if i+1 < r.RetryTimesWhenSendFailed {
			time.Sleep(time.Duration(r.RetryIntervalWhenSendFailed) * time.Millisecond)
		}
	}
	return rs

}

// Remove 删除项
func (r *RedisDelayQueue) Remove(value ...interface{}) int64 {
	return r.client.WithDB(r.DB).WithContext(r.ctx).ZRem(r.key, value...)
}

// TakeOne removes one due message. Zero or no timeout waits indefinitely,
// a negative timeout polls once, and a positive timeout is in seconds.
func (r *RedisDelayQueue) TakeOne(timeout ...int64) string {
	return r.waitOne(r.ctx, true, timeout)
}

// TakeOneBlock leaves the due message in the queue until Acknowledge.
func (r *RedisDelayQueue) TakeOneBlock(ctx context.Context, timeout ...int64) string {
	return r.waitOne(ctx, false, timeout)
}

func (r *RedisDelayQueue) waitOne(ctx context.Context, remove bool, timeout []int64) string {
	var seconds int64
	if len(timeout) > 0 {
		seconds = timeout[0]
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	client := r.client.WithDB(r.DB).WithContext(ctx)
	for ctx.Err() == nil {
		rows := client.ZRangeByScore(r.key, 0, time.Now().Unix(), 0, 1)
		if len(rows) > 0 && (!remove || client.ZRem(r.key, rows[0]) > 0) {
			return rows[0]
		}
		if seconds < 0 {
			break
		}
		wait := time.Second
		if seconds > 0 {
			wait = min(wait, time.Until(deadline))
			if wait <= 0 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(wait):
		}
	}
	return ""
}

// Take 获取一批
func (r *RedisDelayQueue) Take(count int64) []string {
	if count <= 0 {
		return nil
	}
	var score = time.Now().Unix()

	rs := r.client.WithDB(r.DB).WithContext(r.ctx).ZRangeByScore(r.key, 0, score, 0, count)
	if len(rs) <= 0 {
		return nil
	}

	var arr []string
	for _, item := range rs {
		// 争夺消费
		if r.TryPop(item) {
			arr = append(arr, item)
		}
	}
	return arr
}

// TryPop 争夺消费，只有一个线程能够成功删除，
func (r *RedisDelayQueue) TryPop(value interface{}) bool {
	return r.Remove(value) > 0
}

// Acknowledge 确认删除
func (r *RedisDelayQueue) Acknowledge(keys ...string) int64 {
	if len(keys) == 0 {
		return 0
	}
	values := make([]any, len(keys))
	for i, key := range keys {
		values[i] = key
	}
	return r.Remove(values...)
}

// TransferAsync moves messages from a <topic>:Delay sorted set to its main list.
func (r *RedisDelayQueue) TransferAsync(ctx context.Context) {
	dest, ok := strings.CutSuffix(r.key, ":Delay")
	if !ok || dest == "" {
		r.logger.Error("delay transfer requires a <topic>:Delay key")
		return
	}
	client := r.client.WithDB(r.DB).WithContext(ctx)
	mover, ok := client.(interface {
		TransferDue(string, string, int64) (int64, error)
	})
	if !ok {
		r.logger.Error("cache does not support atomic delay transfer")
		return
	}
	interval := time.Duration(max(r.TransferInterval, 1)) * time.Second
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			n, err := mover.TransferDue(r.key, dest, time.Now().Unix())
			if err != nil && ctx.Err() == nil {
				r.logger.Error(err)
			}
			if n == 100 && err == nil {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
