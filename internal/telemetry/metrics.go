package telemetry

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func RecordCount(ctx context.Context, name string, value int64, attrs ...slog.Attr) {
	counter, err := otel.Meter(instrumentationName).Int64Counter(name)
	if err != nil {
		return
	}
	counter.Add(ctx, value, metric.WithAttributes(metricAttributes(attrs)...))
}

func RecordGauge(ctx context.Context, name string, value float64, attrs ...slog.Attr) {
	gauge, err := otel.Meter(instrumentationName).Float64Gauge(name)
	if err != nil {
		return
	}
	gauge.Record(ctx, value, metric.WithAttributes(metricAttributes(attrs)...))
}

func RecordDuration(ctx context.Context, name string, d time.Duration, attrs ...slog.Attr) {
	histogram, err := otel.Meter(instrumentationName).Float64Histogram(name, metric.WithUnit("ms"))
	if err != nil {
		return
	}
	histogram.Record(ctx, float64(d.Milliseconds()), metric.WithAttributes(metricAttributes(attrs)...))
}

func metricAttributes(attrs []slog.Attr) []attribute.KeyValue {
	out := make([]attribute.KeyValue, 0, len(attrs))
	for _, a := range attrs {
		v := a.Value.Resolve()
		switch v.Kind() {
		case slog.KindInt64:
			out = append(out, attribute.Int64(a.Key, v.Int64()))
		case slog.KindFloat64:
			out = append(out, attribute.Float64(a.Key, v.Float64()))
		case slog.KindBool:
			out = append(out, attribute.Bool(a.Key, v.Bool()))
		default:
			out = append(out, attribute.String(a.Key, v.String()))
		}
	}
	return out
}
