package redis

import (
	"context"
	"fmt"

	"github.com/donetkit/contrib-log/glog"
	tracerServer "github.com/donetkit/contrib/tracer"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type TracingHook struct {
	logger       glog.ILoggerEntry
	tracerServer *tracerServer.Server
	attrs        []attribute.KeyValue
}

func newTracingHook(logger glog.ILoggerEntry, tracerServer *tracerServer.Server, attrs []attribute.KeyValue) *TracingHook {
	hook := &TracingHook{
		logger:       logger,
		tracerServer: tracerServer,
		attrs:        attrs,
	}
	return hook
}

func (h *TracingHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h *TracingHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		return h.process(ctx, cmd.Name(), 1, func(ctx context.Context) error { return next(ctx, cmd) })
	}
}

func (h *TracingHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		return h.process(ctx, "pipeline", len(cmds), func(ctx context.Context) error { return next(ctx, cmds) })
	}
}

func (h *TracingHook) process(ctx context.Context, name string, count int, next func(context.Context) error) error {
	db, _ := ctx.Value(dbKey{}).(int)
	if h.logger != nil {
		h.logger.Debugf("db[%d]:redis:%s (%d)", db, name, count)
	}
	if h.tracerServer == nil || h.tracerServer.Tracer == nil || !trace.SpanFromContext(ctx).IsRecording() {
		return next(ctx)
	}
	ctx, span := h.tracerServer.Tracer.Start(ctx, fmt.Sprintf("db[%d]:redis:%s", db, name),
		trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(h.attrs...),
		trace.WithAttributes(attribute.String("db.operation.name", name), attribute.Int("db.redis.num_cmd", count)))
	defer span.End()
	err := next(ctx)
	if err != nil && err != redis.Nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}
