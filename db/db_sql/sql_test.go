package db_sql

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestQueryErrorRecordedBeforeEnd(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer provider.Shutdown(t.Context())
	inst := newDBInstrum([]Option{WithTracerProvider(provider)})
	want := errors.New("query failed")
	err := inst.withSpan(t.Context(), "test", "SELECT 1", func(context.Context, trace.Span) error { return want })
	spans := recorder.Ended()
	if err != want || len(spans) != 1 || spans[0].Status().Code != codes.Error {
		t.Fatal("missing error span")
	}
}
