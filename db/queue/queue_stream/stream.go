package queue_stream

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/donetkit/contrib-log/glog"
	"github.com/donetkit/contrib/utils/cache"
	"github.com/redis/go-redis/v9"
)

type RedisStream struct {
	ctx                         context.Context // Context
	DB                          int             // redis DB 默认为 0
	key                         string          // 消息队列key
	Topic                       string          // 消息队列主题
	ThrowOnFailure              bool            // 失败时抛出异常。默认false
	RetryTimesWhenSendFailed    int             // 发送消息失败时的重试次数。默认3次
	RetryIntervalWhenSendFailed int             // 重试间隔。默认1000ms
	nextRetry                   atomic.Int64
	RetryInterval               int64        // 重新处理确认队列中死信的间隔。默认60s
	MaxLength                   int64        // 最大队列长度。要保留的消息个数，超过则移除较老消息，非精确，实际上略大于该值，默认100万
	MaxRetry                    int64        // 最大重试次数。超过该次数后，消息将被抛弃，默认10次
	BlockTime                   int64        // 异步消费时的阻塞时间。默认15秒
	StartId                     string       // 开始编号。独立消费时使用，消费组消费时不使用，默认0-0
	Group                       string       // 消费者组。指定消费组后，不再使用独立消费。通过SetGroup可自动创建消费组
	consumer                    string       // 消费者
	client                      cache.ICache // redis client
	FromLastOffset              bool         // 首次消费时的消费策略  默认值false，表示从头部开始消费，等同于RocketMQ/Java版的CONSUME_FROM_FIRST_OFFSET  一个新的订阅组第一次启动从队列的最前位置开始消费，后续再启动接着上次消费的进度开始消费。
	groupMu                     sync.RWMutex
	cursor                      chan struct{}
	logger                      glog.ILoggerEntry // logger
}

func New(client cache.ICache, key string, logger glog.ILogger) *RedisStream {
	hostname, _ := os.Hostname()
	if logger == nil {
		logger = glog.New()
	}
	return &RedisStream{
		cursor:                      make(chan struct{}, 1),
		RetryTimesWhenSendFailed:    3,
		RetryIntervalWhenSendFailed: 1000,
		logger:                      logger.WithField("MQ-Redis-Stream", "MQ-Redis-Stream"),
		consumer:                    fmt.Sprintf("%s@%d", hostname, os.Getpid()),
		key:                         key,
		Topic:                       key,
		RetryInterval:               60,
		MaxLength:                   1_000_000,
		MaxRetry:                    10,
		BlockTime:                   15,
		StartId:                     "0-0",
		client:                      client,
		ctx:                         context.Background(),
	}
}

// Count 个数
func (r *RedisStream) Count() int64 {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XLen(r.key)
}

// IsEmpty 集合是否为空
func (r *RedisStream) IsEmpty() bool {
	return r.Count() == 0

}

// SetGroup 设置消费组。如果消费组不存在则创建
func (r *RedisStream) SetGroup(group string) bool {
	if group == "" {
		return false
	}
	r.groupMu.Lock()
	defer r.groupMu.Unlock()
	r.Group = group
	return r.ensureGroup(group)
}

func (r *RedisStream) group() string {
	r.groupMu.RLock()
	defer r.groupMu.RUnlock()
	return r.Group
}

func (r *RedisStream) ensureGroup(group string) bool {
	if group == "" {
		return false
	}
	// XGROUP CREATE leaves an existing group's cursor untouched.
	return r.GroupCreate(group)
}

// GetGroups 获取消费分组信息
func (r *RedisStream) GetGroups() []redis.XInfoGroup {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XInfoGroups(r.key)
}

// GroupCreate 创建消费组
// group 消费组名称开始编号。
// startIds 0表示从开头，$表示从末尾，收到下一条生产消息才开始消费 stream不存在，则会报错，所以在后面 加上 MkStream
func (r *RedisStream) GroupCreate(group string, startIds ...string) bool {
	if len(group) == 0 {
		return false
	}
	startId := "0"
	if r.FromLastOffset {
		startId = "$"
	}
	if len(startIds) > 0 {
		startId = startIds[0]
	}

	return r.client.WithDB(r.DB).WithContext(r.ctx).XGroupCreateMkStream(r.key, group, startId) == "OK"
}

// GroupDestroy 销毁消费组
// group 消费组名称
func (r *RedisStream) GroupDestroy(group string) int64 {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XGroupDestroy(r.key, group)
}

// Pending 获取等待列表消息
// group 消费组名称
func (r *RedisStream) Pending(group string, startId string, endId string, count ...int64) []redis.XPendingExt {
	if len(group) == 0 {
		return nil
	}
	if len(startId) == 0 {
		startId = "-"
	}
	if len(endId) == 0 {
		endId = "+"
	}
	var pendingCount int64 = 100
	if len(count) > 0 {
		pendingCount = count[0]
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XPendingExt(r.key, group, startId, endId, pendingCount)
}

// GetPending 获取等待列表
// group 消费组名称信息
func (r *RedisStream) GetPending(group string) *redis.XPending {
	if len(group) == 0 {
		return nil
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XPending(r.key, group)
}

// GroupDeleteConsumer 销毁消费者
// group 消费组名称
// consumer 消费者
// returns 返回消费者在被删除之前所拥有的待处理消息数量
func (r *RedisStream) GroupDeleteConsumer(group string, consumer string) int64 {
	if len(group) == 0 {
		return 0
	}
	if len(consumer) == 0 {
		return 0
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XGroupDelConsumer(r.key, group, consumer)
}

// GroupSetId 设置消费组Id group 消费组名称 startId 开始编号
func (r *RedisStream) GroupSetId(group string, startId string) bool {
	if len(group) == 0 {
		return false
	}
	if len(startId) == 0 {
		startId = "$"
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XGroupSetID(r.key, group, startId) == "OK"
}

// ReadGroup 消费组消费  group 消费组名称  consumer 消费组  count 消息个数
func (r *RedisStream) ReadGroup(group string, consumer string, count int64) []redis.XMessage {
	if len(group) == 0 {
		return nil
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XReadGroup(r.key, group, consumer, count, -1)
}

// ReadGroupBlock 消费组消费
// group 消费组
// consumer 消费组
// count 消息个数
// block 阻塞毫秒数，0表示永远
// id 消息id
func (r *RedisStream) ReadGroupBlock(group string, consumer string, count int64, block int64, id ...string) []redis.XMessage {
	if len(group) == 0 {
		return nil
	}

	return r.client.WithDB(r.DB).WithContext(r.ctx).XReadGroup(r.key, group, consumer, count, block, id...)
}

// GetInfo 队列信息
func (r *RedisStream) GetInfo() *redis.XInfoStream {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XInfoStream(r.key)
}

// GetConsumers 获取消费者
// group 消费组
func (r *RedisStream) GetConsumers(group string) []redis.XInfoConsumer {
	if len(group) == 0 {
		return nil
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XInfoConsumers(r.key, group)
}

// Acknowledge 消费确认
func (r *RedisStream) Acknowledge(keys ...string) int64 {
	var rs int64
	group := r.group()
	for _, key := range keys {
		rs += r.Ack(group, key)
	}
	return rs
}

// Add 生产添加
func (r *RedisStream) Add(value interface{}, msgId ...string) string {
	if value == nil {
		return "" //, errors.New("argument null exception error: value is null")
	}

	trim := r.MaxLength > 0
	var id = ""
	if len(msgId) > 0 {
		id = msgId[0]
	}
	return r.AddInternal(value, id, trim, true)
}

func (r *RedisStream) AddInternal(value interface{}, msgId string, trim bool, retryOnFailed bool) string {
	for i := 0; i < r.RetryTimesWhenSendFailed; i++ {
		var id = r.client.WithDB(r.DB).WithContext(r.ctx).XAdd(r.key, msgId, trim, r.MaxLength, value)
		if id != "" || !retryOnFailed {
			return id
		}
		if i+1 < r.RetryTimesWhenSendFailed {
			time.Sleep(time.Millisecond * time.Duration(r.RetryIntervalWhenSendFailed))
		}
	}

	return ""
}

// Adds 批量生产添加
func (r *RedisStream) Adds(values []interface{}) int {
	if len(values) == 0 {
		return 0
	}
	pipe := r.client.WithDB(r.DB).WithContext(r.ctx).Pipeline()
	cmds := make([]*redis.StringCmd, 0, len(values))
	for _, v := range values {
		if v == nil {
			continue
		}
		value, ok := v.(string)
		if !ok {
			b, err := json.Marshal(v)
			if err != nil {
				continue
			}
			value = string(b)
		}
		arg := &redis.XAddArgs{Stream: r.key, Values: map[string]any{r.key: value}}
		if r.MaxLength > 0 {
			arg.MaxLen = r.MaxLength
			arg.Approx = true
		}
		cmds = append(cmds, pipe.XAdd(r.ctx, arg))
	}
	if len(cmds) == 0 {
		return 0
	}
	if _, err := pipe.Exec(r.ctx); err != nil && r.logger != nil {
		r.logger.Error(err)
	}
	n := 0
	for _, cmd := range cmds {
		if cmd.Err() == nil && cmd.Val() != "" {
			n++
		}
	}
	return n
}

// Take 批量消费获取，前移指针StartId
func (r *RedisStream) Take(count int64) []redis.XMessage {
	group := r.group()
	if group != "" {
		if rows, _ := r.retryAck(group, count); len(rows) > 0 {
			return rows
		}
		return r.ReadGroup(group, r.consumer, count)
	}
	return r.takeStandalone(r.ctx, count, -1)
}

// TakeOne 消费获取一个
func (r *RedisStream) TakeOne() []redis.XMessage {
	return r.Take(1)
}

// TakeOneBlock 异步消费获取一个
func (r *RedisStream) TakeOneBlock(ctx context.Context, timeout int64) []redis.XMessage {
	return r.takeMessageBlock(ctx, 1, timeout)
}

func (r *RedisStream) SetNextId(id string) {
	r.cursor <- struct{}{}
	defer func() { <-r.cursor }()
	r.StartId = id
}

// RetryAck reassigns stale entries to this consumer and reports successful claims.
func (r *RedisStream) RetryAck() int {
	_, n := r.retryAck(r.group(), 0)
	return n
}

// XREADGROUP with ">" never returns previously delivered entries. Return
// XCLAIM's result directly to readers instead of waiting for a new message.
func (r *RedisStream) retryAck(group string, limit int64) ([]redis.XMessage, int) {
	if group == "" {
		return nil, 0
	}
	now := time.Now()
	prev := r.nextRetry.Load()
	retry := time.Duration(r.RetryInterval) * time.Second
	if prev > now.UnixMilli() || !r.nextRetry.CompareAndSwap(prev, now.Add(retry).UnixMilli()) {
		return nil, 0
	}
	var rows []redis.XMessage
	n := 0
	start := "-"
	for {
		pending := r.Pending(group, start, "+", 100)
		for _, entry := range pending {
			if entry.Idle < retry {
				continue
			}
			claimed := r.Claim(group, r.consumer, entry.ID, retry.Milliseconds())
			if len(claimed) == 0 {
				continue
			}
			if entry.RetryCount > r.MaxRetry {
				r.Ack(group, entry.ID)
				continue
			}
			n += len(claimed)
			if limit > 0 {
				rows = append(rows, claimed...)
				if int64(len(rows)) >= limit {
					// A later read should drain remaining stale entries without a full retry delay.
					r.nextRetry.Store(0)
					return rows, n
				}
			}
		}
		if len(pending) < 100 {
			break
		}
		start = "(" + pending[len(pending)-1].ID
	}
	for _, item := range r.GetConsumers(group) {
		if item.Pending == 0 && item.Idle > time.Hour {
			r.GroupDeleteConsumer(group, item.Name)
		}
	}
	return rows, n
}

// Read 原始独立消费
// startId 开始编号 特殊的$，表示接收从阻塞那一刻开始添加到流的消息
// count 消息个数
func (r *RedisStream) Read(startId string, count int64) []redis.XMessage {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XRead(r.key, startId, count, -1)
}

// ReadBlock 原始独立消费
// startId 开始编号 特殊的$，表示接收从阻塞那一刻开始添加到流的消息
// count 消息个数
// block 阻塞毫秒数，0表示永远
func (r *RedisStream) ReadBlock(startId string, count int64, block int64) []redis.XMessage {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XRead(r.key, startId, count, block)
}

// Claim 改变待处理消息的所有权，抢夺他人未确认消息
// group 消费组名称
// consumer 目标消费者
// id 消息Id
// msIdle 空闲时间。默认3600_000
func (r *RedisStream) Claim(group string, consumer string, id string, msIdle int64) []redis.XMessage {
	if len(group) == 0 || len(consumer) == 0 {
		return nil
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XClaim(r.key, group, consumer, id, msIdle)

}

// Ack 确认消息
// group 消费组名称
// id 消息Id
func (r *RedisStream) Ack(group string, id string) int64 {
	if len(group) == 0 {
		return 0
	}
	if len(id) == 0 {
		return 0
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XAck(r.key, group, id)
}

// TakeMessageBlock 异步消费获取一个 timeout 超时时间，默认0秒永远阻塞
func (r *RedisStream) TakeMessageBlock(count int64, timeout int64) []redis.XMessage {
	return r.takeMessageBlock(r.ctx, count, timeout)
}

func (r *RedisStream) takeMessageBlock(ctx context.Context, count, timeout int64) []redis.XMessage {
	return r.takeForGroup(ctx, r.group(), count, timeout)
}

// Keep reading and advancing the standalone cursor in one critical section.
func (r *RedisStream) takeStandalone(ctx context.Context, count, block int64) []redis.XMessage {
	select {
	case r.cursor <- struct{}{}:
		defer func() { <-r.cursor }()
	case <-ctx.Done():
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	rows := r.client.WithDB(r.DB).WithContext(ctx).XRead(r.key, r.StartId, count, block)
	if len(rows) > 0 {
		r.StartId = rows[len(rows)-1].ID
	}
	return rows
}

func (r *RedisStream) takeForGroup(ctx context.Context, group string, count, timeout int64) []redis.XMessage {
	if ctx.Err() != nil {
		return nil
	}
	if group == "" {
		return r.takeStandalone(ctx, count, timeout*1000)
	}
	if rows, _ := r.retryAck(group, count); len(rows) > 0 {
		return rows
	}
	client := r.client.WithDB(r.DB).WithContext(ctx)
	rows := client.XReadGroup(r.key, group, r.consumer, count, timeout*1000, ">")
	if len(rows) == 0 && ctx.Err() == nil {
		// Read the current consumer's pending entries without another blocking wait.
		rows = client.XReadGroup(r.key, group, r.consumer, count, -1, "0")
	}
	return rows
}

// ConsumeBlock captures the subscription once so an acknowledgement always
// goes to the same group as the read.
func (r *RedisStream) ConsumeBlock(ctx context.Context, onMessage func([]redis.XMessage) bool) {
	group, timeout := r.group(), r.BlockTime
	go func() {
		if ctx.Err() != nil {
			return
		}
		r.ensureGroup(group)
		for ctx.Err() == nil {
			rows := r.takeForGroup(ctx, group, 1, timeout)
			if len(rows) == 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				continue
			}
			if onMessage(rows) && group != "" {
				for _, msg := range rows {
					r.Ack(group, msg.ID)
				}
			}
		}
	}()
}

// Delete 删除指定消息
// id 消息Id
func (r *RedisStream) Delete(id ...string) int64 {
	if len(id) == 0 {
		return 0
	}
	return r.client.WithDB(r.DB).WithContext(r.ctx).XDel(r.key, id...)
}

// Trim 裁剪队列到指定大小
// maxLen 最大长度。为了提高效率，最大长度并没有那么精准
func (r *RedisStream) Trim(maxLen int64) int64 {
	return r.client.WithDB(r.DB).WithContext(r.ctx).XTrimMaxLen(r.key, maxLen)
}

// Range  获取区间消息
func (r *RedisStream) Range(startId string, endId string, count ...int64) []redis.XMessage {
	if len(startId) == 0 {
		startId = "-"
	}
	if len(endId) == 0 {
		endId = "+"
	}

	if len(count) > 0 {
		return r.client.WithDB(r.DB).WithContext(r.ctx).XRangeN(r.key, startId, endId, count[0])
	}

	return r.client.WithDB(r.DB).WithContext(r.ctx).XRange(r.key, startId, endId)
}

// RangeTimeSpan 获取区间消息
func (r *RedisStream) RangeTimeSpan(start int64, end int64, count ...int64) []redis.XMessage {
	return r.Range(fmt.Sprintf("%d-0", start), fmt.Sprintf("%d-0", end), count...)
}
