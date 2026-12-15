package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/posthog/posthog-go/v2"
	"go.opentelemetry.io/otel/trace"
)

const (
	anonymousDistinctID = "anonymous"
	stackSkip           = 4
)

type exceptionSink interface {
	Enqueue(posthog.Message) error
	CloseWithContext(ctx context.Context) error
}

type exceptionReporter struct {
	sink     exceptionSink
	resource Resource
}

var exceptions atomic.Pointer[exceptionReporter]

func newPostHogClient(token, host string) (exceptionSink, error) {
	client, err := posthog.NewWithConfig(token, posthog.Config{
		Endpoint: host,
		Logger:   postHogLogger{},
	})
	if err != nil {
		return nil, fmt.Errorf("create posthog client: %w", err)
	}
	return client, nil
}

func ReportError(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	slog.Default().LogAttrs(ctx, slog.LevelError, msg, append(attrs, slog.Any("error", err))...)
	alerts.Load().notifyError(ctx, msg, err)
	exceptions.Load().capture(ctx, msg, err.Error(), true, attrs)
}

func reportPanic(ctx context.Context, recovered any, stack []byte) {
	slog.Default().LogAttrs(ctx, slog.LevelError, "panic recovered",
		slog.String("panic", fmt.Sprint(recovered)),
		slog.String("stack", string(stack)),
	)
	alerts.Load().notifyPanic(ctx, recovered)
	exceptions.Load().capture(ctx, "panic", fmt.Sprint(recovered), false, nil)
}

func (r *exceptionReporter) capture(ctx context.Context, title, detail string, handled bool, attrs []slog.Attr) {
	if r == nil {
		return
	}

	props := posthog.NewProperties().
		Set("operation", title).
		Set("service", r.resource.Service).
		Set("environment", r.resource.Env).
		Set("version", r.resource.Version)
	for _, a := range redactAttrs(attrs) {
		props.Set(a.Key, Scrub(a.Value.Resolve().String()))
	}
	if route := routeOf(ctx); route != "" {
		props.Set("route", route)
	}
	if id := RequestID(ctx); id != "" {
		props.Set("request_id", id)
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		props.Set("trace_id", sc.TraceID().String()).Set("span_id", sc.SpanID().String())
	}
	if id := sessionID(ctx); id != "" {
		props.Set("$session_id", id)
	}

	distinctID := anonymousDistinctID
	if id, ok := userOf(ctx); ok {
		distinctID = id.String()
	}

	extractor := posthog.DefaultStackTraceExtractor{InAppDecider: posthog.SimpleInAppDecider}
	err := r.sink.Enqueue(posthog.Exception{
		DistinctId: distinctID,
		Timestamp:  time.Now(),
		Properties: props,
		Options:    posthog.NewOptions().Set("process_person_profile", false),
		ExceptionList: []posthog.ExceptionItem{{
			Type:       title,
			Value:      Scrub(detail),
			Mechanism:  &posthog.ExceptionMechanism{Handled: &handled},
			Stacktrace: extractor.GetStackTrace(stackSkip),
		}},
	})
	if err != nil {
		slog.WarnContext(ctx, "posthog: drop exception", slog.Any("error", err))
	}
}

func routeOf(ctx context.Context) string {
	if rc := chi.RouteContext(ctx); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

type postHogLogger struct{}

func (postHogLogger) Debugf(string, ...any) {}

func (postHogLogger) Logf(string, ...any) {}

func (postHogLogger) Warnf(format string, args ...any) {
	slog.Warn("posthog", slog.String("error", Scrub(fmt.Sprintf(format, args...))))
}

func (postHogLogger) Errorf(format string, args ...any) {
	slog.Warn("posthog", slog.String("error", Scrub(fmt.Sprintf(format, args...))))
}
