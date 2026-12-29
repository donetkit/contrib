package main

import (
	"context"
	"fmt"
	"time"

	"github.com/donetkit/contrib-log/glog"
	"github.com/donetkit/contrib/db/queue/queue_stream"
	rredis "github.com/donetkit/contrib/db/redis"
	"github.com/donetkit/contrib/tracer"
	"github.com/redis/go-redis/v9"
)

const (
	service     = "redis-mq-test"
	environment = "development" // "production" "development"
	topic       = "Full_Queue_Test_Dev"
)

var logs = glog.New()

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var traceServer *tracer.Server

	fs := tracer.NewFallbackSampler(1)
	tp, err := tracer.NewTracerProvider(service, "127.0.0.1", environment, 4318, fs)
	if err == nil {
		jaeger := tracer.Jaeger{}
		traceServer = tracer.New(tracer.WithName(service), tracer.WithProvider(tp), tracer.WithPropagators(jaeger))
	}

	var RedisClient = rredis.New(rredis.WithLogger(logs), rredis.WithAddr("127.0.0.1"), rredis.WithDB(13), rredis.WithPassword(""), rredis.WithTracer(traceServer))

	defer RedisClient.Close()
	fullRedis := queue_stream.NewStreamQueue(RedisClient, logs)

	queue1 := fullRedis.GetStreamQueue(topic)
	queue1.BlockTime = 5
	queue1.SetGroup("Group1")
	queue1.ConsumeBlock(ctx, Consumer1)

	queue2 := fullRedis.GetStreamQueue(topic)
	queue2.SetGroup("Group2")
	queue2.ConsumeBlock(ctx, Consumer2)

	go func() {
		Public(fullRedis, topic)
	}()

	//cancel()

	time.Sleep(time.Second * 3600)

}

type MyModel struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func Public(fullRedis *queue_stream.StreamQueue, topic string) {
	var index = 0
	queue1 := fullRedis.GetStreamQueue(topic)
	queue1.MaxLength = 1000
	for {
		queue1.Add(MyModel{Id: fmt.Sprintf("%d", index), Name: fmt.Sprintf("掌聲%d", index)})
		time.Sleep(time.Millisecond * 10)
		index++
		if index > 20 {
			break
		}
	}
}

func Consumer1(msg []redis.XMessage) bool {
	logs.Debug("==========Consumer1==========", msg)
	return true
}

func Consumer2(msg []redis.XMessage) bool {
	logs.Debug("==========Consumer2==========", msg)
	return true
}
