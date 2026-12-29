package queue_reliable

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/donetkit/contrib-log/glog"
	"github.com/donetkit/contrib/db/queue/queue_delay"
	"github.com/donetkit/contrib/utils/cache"
	"github.com/donetkit/contrib/utils/gjson"
	"github.com/donetkit/contrib/utils/grand"
	chost "github.com/donetkit/contrib/utils/host"
	"github.com/redis/go-redis/v9"
)

type RedisQueueStatus struct {
	Key         string // 标识消费者的唯一Key
	MachineName string // 机器名
	UserName    string // 用户名
	ProcessId   int    // 进程Id
	Ip          string // Ip地址
	CreateTime  int64  // 开始时间
	LastActive  int64  // 最后活跃时间
	Consumes    int64  // 消费消息数
	Acks        int64  // 确认消息数
}

type RedisReliableQueue struct {
	mu                          sync.Mutex
	nextRetry                   time.Time
	delay                       *queue_delay.RedisDelayQueue
	delayOnce                   sync.Once
	cancel                      context.CancelFunc
	ctx                         context.Context   // Context
	DB                          int               // redis DB 默认为 0
	key                         string            // 消息队列key
	ThrowOnFailure              bool              // 失败时抛出异常。默认false
	RetryTimesWhenSendFailed    int               // 发送消息失败时的重试次数。默认3次
	RetryIntervalWhenSendFailed int               // 重试间隔。默认1000ms
	AckKey                      string            // 用于确认的列表
	RetryInterval               int64             // 重新处理确认队列中死信的间隔。默认60s
	MinPipeline                 int64             // 最小管道阈值，达到该值时使用管道，默认3
	count                       int64             // 个数
	IsEmpty                     bool              // 是否为空
	Status                      RedisQueueStatus  // 消费状态
	logger                      glog.ILoggerEntry // logger
	l                           glog.ILogger      // logger
	client                      cache.ICache      // cache client
}

func CreateStatus() RedisQueueStatus {
	hostname, _ := os.Hostname()
	return RedisQueueStatus{
		Key:         grand.RandAllString(8),
		MachineName: hostname,
		UserName:    "",
		ProcessId:   os.Getpid(),
		Ip:          chost.GetOutBoundIp(),
		CreateTime:  time.Now().UnixMilli(),
		LastActive:  time.Now().UnixMilli(),
	}
}

func New(client cache.ICache, key string, logger glog.ILogger) *RedisReliableQueue {
	if logger == nil {
		logger = glog.New()
	}
	status := CreateStatus()
	ctx, cancel := context.WithCancel(context.Background())
	return &RedisReliableQueue{Status: status, cancel: cancel,
		key:                         key,
		RetryTimesWhenSendFailed:    3,
		RetryIntervalWhenSendFailed: 1000,
		RetryInterval:               60,
		MinPipeline:                 3,
		logger:                      logger.WithField("mq_redis_reliable", "mq_redis_reliable"),
		l:                           logger,
		AckKey:                      fmt.Sprintf("%s:Ack:%s", key, status.Key),
		client:                      client,
		ctx:                         ctx,
	}
}

// Add 批量生产添加
func (r *RedisReliableQueue) Add(values ...interface{}) int64 {
	if values == nil || len(values) == 0 {
		return 0
	}

	var rs int64
	for i := 0; i < r.RetryTimesWhenSendFailed; i++ {
		// 返回插入后的LIST长度。Redis执行命令不会失败，因此正常插入不应该返回0，如果返回了0或者空，可能是中间代理出了问题
		rs = r.client.WithDB(r.DB).WithContext(r.ctx).LPush(r.key, values...)
		if rs > 0 {
			return rs
		}
		r.logger.Debug(fmt.Sprintf("发布到队列[%s]失败！", r.key))

		if i+1 < r.RetryTimesWhenSendFailed {
			time.Sleep(time.Millisecond * time.Duration(r.RetryIntervalWhenSendFailed))
		}
	}
	return rs

}

// TakeOne 消费获取，从Key弹出并备份到AckKey，支持阻塞
// 假定前面获取的消息已经确认，因该方法内部可能回滚确认队列，避免误杀
// timeout 超时时间，默认0秒永远阻塞；负数表示直接返回，不阻塞。
func (r *RedisReliableQueue) TakeOne(timeout ...int64) string {
	r.RetryAck()
	var timeOut int64
	if len(timeout) > 0 {
		timeOut = timeout[0]
	}
	var rs string
	if timeOut >= 0 {
		rs = r.client.WithDB(r.DB).WithContext(r.ctx).BRPopLPush(r.key, r.AckKey, time.Second*time.Duration(timeOut))
	} else {
		rs = r.client.WithDB(r.DB).WithContext(r.ctx).RPopLPush(r.key, r.AckKey)
	}
	if len(rs) > 0 {
		r.record(1, 0)
	}
	return rs
}

// Take 批量消费获取，从Key弹出并备份到AckKey
// 假定前面获取的消息已经确认，因该方法内部可能回滚确认队列，避免误杀
// count 要消费的消息个数
func (r *RedisReliableQueue) Take(count ...int) []string {
	var cCount = 1
	if len(count) > 0 {
		cCount = count[0]
	}
	var values []string
	for i := 0; i < cCount; i++ {
		rs := r.client.WithDB(r.DB).WithContext(r.ctx).RPopLPush(r.key, r.AckKey)
		if rs != "" {
			values = append(values, rs)
		}
	}
	r.record(int64(len(values)), 0)
	return values

}

// Acknowledge 确认消费，从AckKey中删除
func (r *RedisReliableQueue) Acknowledge(keys ...string) int64 {
	var rs int64
	defer func() { r.record(0, rs) }()
	for _, item := range keys {
		val := r.client.WithDB(r.DB).WithContext(r.ctx).LRem(r.AckKey, 1, item)
		if val > 0 {
			rs += val
		}
	}
	return rs

}

func (r *RedisReliableQueue) record(consumes, acks int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Status.Consumes += consumes
	r.Status.Acks += acks
}

func (r *RedisReliableQueue) Close() { r.cancel() }

// InitDelay 初始化延迟队列功能。生产者自动初始化，消费者最好能够按队列初始化一次
// 该功能是附加功能，需要消费者主动调用，每个队列的多消费者开一个即可。
//
//	核心工作是启动延迟队列的TransferAsync大循环，每个进程内按队列开一个最合适，多了没有用反而形成争夺。
func (r *RedisReliableQueue) InitDelay() {
	r.delayOnce.Do(func() {
		r.delay = queue_delay.New(r.client, r.key+":Delay", r.l)
		r.delay.DB = r.DB
		r.delay.TransferAsync(r.ctx)
	})
}

// AddDelay 添加延迟消息
func (r *RedisReliableQueue) AddDelay(value interface{}, delay int64) int64 {
	r.InitDelay()
	return r.delay.Add(value, delay)
}

// Publish 高级生产消息。消息体和消息键分离，业务层指定消息键，可随时查看或删除，同时避免重复生产
//
//	Publish 必须跟 Consume 配对使用。
//
// messages 消息字典，id为键，消息体为值
// expire 消息体过期时间，单位秒
func (r *RedisReliableQueue) Publish(messages map[string]interface{}, expire int64) int64 {
	client := r.client.WithDB(r.DB).WithContext(r.ctx)
	keys := make([]any, 0, len(messages))
	for key, val := range messages {
		if err := client.Set(key, val, time.Duration(max(0, expire))*time.Second); err != nil {
			r.logger.Error(err)
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return 0
	}
	return client.LPush(r.key, keys...)

}

// Consume processes one published body. A positive result acknowledges the
// message. A non-positive result leaves it pending for a later retry.
func (r *RedisReliableQueue) Consume(fn func(value interface{}) int64, timeOut ...int64) int64 {
	if fn == nil {
		return 0
	}
	id := r.TakeOne(timeOut...)
	if id == "" {
		return 0
	}
	client := r.client.WithDB(r.DB).WithContext(r.ctx)
	body, err := client.GetString(id)
	if errors.Is(err, redis.Nil) {
		// The body expired or another consumer already completed it.
		r.Acknowledge(id)
		return 0
	}
	if err != nil {
		r.logger.Error(err)
		return 0
	}
	result := fn(body)
	if result > 0 {
		client.Delete(id)
		r.Acknowledge(id)
	}
	return result
}

// TakeAck 从确认列表弹出消息，用于消费中断后，重新恢复现场时获取
// 理论上Ack队列只存储极少数数据
func (r *RedisReliableQueue) TakeAck(count ...int) []string {
	var cCount = 1
	if len(count) > 0 {
		cCount = count[0]
	}
	if cCount < 0 {
		return nil
	}
	var rs []string
	for i := 0; i < cCount; i++ {
		result := r.client.WithDB(r.DB).WithContext(r.ctx).RPop(r.AckKey)
		if result != "" {
			rs = append(rs, result)
		}
	}
	return rs

}

// ClearAllAck 清空所有Ack队列。危险操作！！！
func (r *RedisReliableQueue) ClearAllAck() {
	keys := r.scan(r.key + ":Ack:")
	if len(keys) > 0 {
		r.client.WithDB(r.DB).WithContext(r.ctx).Delete(keys...)
	}
}

func (r *RedisReliableQueue) scan(prefix string) []string {
	client := r.client.WithDB(r.DB).WithContext(r.ctx)
	var cursor uint64
	var keys []string
	for {
		page, next := client.Scan(cursor, prefix+"*", 1000)
		for _, key := range page {
			if strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}
		}
		cursor = next
		if cursor == 0 {
			return keys
		}
	}
}

// RetryAck retries unacknowledged work at the configured interval per queue.
func (r *RedisReliableQueue) RetryAck() {
	now := time.Now()
	r.mu.Lock()
	if now.Before(r.nextRetry) {
		r.mu.Unlock()
		return
	}
	r.nextRetry = now.Add(time.Second * time.Duration(r.RetryInterval))
	r.mu.Unlock()
	r.RollbackAck(r.key, r.AckKey)
	status := r.updateStatus()
	if r.client.WithDB(r.DB).WithContext(r.ctx).SetNX(r.key+":AllStatus", status, time.Duration(r.RetryInterval)*time.Second) {
		r.RollbackAllAck()
	}
}

// RollbackAck 回滚指定AckKey内的消息到Key
func (r *RedisReliableQueue) RollbackAck(key, ackKey string) []string {
	if key == ackKey {
		return nil
	}
	var data []string
	for {

		result := r.client.WithDB(r.DB).WithContext(r.ctx).RPopLPush(ackKey, key)
		if result == "" {
			break
		}
		data = append(data, result)
	}
	return data
}

// UpdateStatus 更新状态
func (r *RedisReliableQueue) UpdateStatus() { r.updateStatus() }

func (r *RedisReliableQueue) updateStatus() RedisQueueStatus {
	r.mu.Lock()
	r.Status.LastActive = time.Now().UnixMilli()
	status := r.Status
	r.mu.Unlock()
	if err := r.client.WithDB(r.DB).WithContext(r.ctx).Set(r.key+":Status:"+status.Key, status, 7*24*time.Hour); err != nil {
		r.logger.Error(err)
	}
	return status
}

// RollbackAllAck requeues stale consumers' work. Leave unknown owners alone.
func (r *RedisReliableQueue) RollbackAllAck() int64 {
	client := r.client.WithDB(r.DB).WithContext(r.ctx)
	prefix := r.key + ":Status:"
	var count int64
	for _, key := range r.scan(prefix) {
		raw, err := client.GetString(key)
		var status RedisQueueStatus
		if err != nil || gjson.Unmarshal(raw, &status) != nil || status.Key == "" || prefix+status.Key != key {
			continue
		}
		if time.Since(time.UnixMilli(status.LastActive)) <= time.Duration(r.RetryInterval+10)*time.Second {
			continue
		}
		ackKey := r.key + ":Ack:" + status.Key
		if ackKey == r.AckKey {
			continue
		}
		count += int64(len(r.RollbackAck(r.key, ackKey)))
	}
	return count
}
