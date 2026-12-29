package tracer

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.10.0"
)

// NewTracerProvider exports OTLP/HTTP traces. Local collectors use HTTP,
// remote collectors use HTTPS. Use NewOTLPProvider for custom transport options.
func NewTracerProvider(service, host, development string, port int, sampler trace.Sampler) (*trace.TracerProvider, error) {
	if port == 6831 || port == 6832 {
		return nil, fmt.Errorf("legacy Jaeger UDP port %d: configure OTLP/HTTP (typically 4318)", port)
	}
	if host == "" || port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid OTLP endpoint")
	}
	opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(net.JoinHostPort(host, strconv.Itoa(port)))}
	if strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback() {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	return NewOTLPProvider(context.Background(), service, development, sampler, opts...)
}

func NewOTLPProvider(ctx context.Context, service, development string, sampler trace.Sampler, opts ...otlptracehttp.Option) (*trace.TracerProvider, error) {
	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	providerOpts := []trace.TracerProviderOption{
		trace.WithBatcher(exp),
		trace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceNameKey.String(service), attribute.String("environment", development))),
	}
	if sampler != nil {
		providerOpts = append(providerOpts, trace.WithSampler(sampler))
	}
	return trace.NewTracerProvider(providerOpts...), nil
}
