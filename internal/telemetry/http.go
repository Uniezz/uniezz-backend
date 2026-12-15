package telemetry

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

const (
	RequestIDHeader = "X-Request-ID"
	SessionIDHeader = "X-PostHog-Session-Id"
)

const unmatchedRoute = "unmatched"

const statusClientClosedRequest = 499

type requestUserKey struct{}

type sessionIDKey struct{}

type requestUser struct {
	id uuid.UUID
}

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func Middleware(next http.Handler) http.Handler {
	return otelhttp.NewHandler(requests(next), "http.server",
		otelhttp.WithFilter(isNotHealthCheck),
		otelhttp.WithSpanNameFormatter(spanNameBeforeRouting),
		otelhttp.WithPublicEndpointFn(ignoreClientSamplingDecision),
	)
}

func isNotHealthCheck(r *http.Request) bool {
	return !isHealthCheck(r)
}

func spanNameBeforeRouting(_ string, r *http.Request) string {
	return r.Method
}

func ignoreClientSamplingDecision(*http.Request) bool {
	return true
}

func isHealthCheck(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/healthz/")
}

func requestID(incoming string) string {
	if validRequestID.MatchString(incoming) {
		return incoming
	}
	return uuid.NewString()
}

func requests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		id := requestID(r.Header.Get(RequestIDHeader))
		w.Header().Set(RequestIDHeader, id)

		ctx := context.WithValue(withRequestID(r.Context(), id), requestUserKey{}, &requestUser{})
		if session := r.Header.Get(SessionIDHeader); validRequestID.MatchString(session) {
			ctx = context.WithValue(ctx, sessionIDKey{}, session)
		}
		r = r.WithContext(ctx)

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if recovered := recover(); recovered != nil {
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				reportPanic(ctx, recovered, debug.Stack())
				if ww.Status() == 0 {
					writeInternalError(ww)
				}
			}

			if isHealthCheck(r) {
				return
			}
			logRequest(r, ww.Status(), time.Since(start))
		}()

		next.ServeHTTP(ww, r)
	})
}

func SetUserID(ctx context.Context, id uuid.UUID) {
	if u, ok := ctx.Value(requestUserKey{}).(*requestUser); ok {
		u.id = id
	}
}

func sessionID(ctx context.Context) string {
	id, _ := ctx.Value(sessionIDKey{}).(string)
	return id
}

func userOf(ctx context.Context) (uuid.UUID, bool) {
	u, ok := ctx.Value(requestUserKey{}).(*requestUser)
	if !ok || u.id == uuid.Nil {
		return uuid.Nil, false
	}
	return u.id, true
}

func writeInternalError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "internal_error"})
}

func logRequest(r *http.Request, status int, duration time.Duration) {
	ctx := r.Context()
	status = cmp.Or(status, http.StatusOK)
	// The client hung up, which cancels the request's queries; the 500 that follows reached nobody.
	if status >= http.StatusInternalServerError && ctx.Err() != nil {
		status = statusClientClosedRequest
	}

	route := routeOf(ctx)
	if route == "" {
		route = unmatchedRoute
	}

	nameSpanByRoute(trace.SpanFromContext(ctx), r.Method, route)

	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("route", route),
		slog.Int("status", status),
		slog.Float64("duration_ms", float64(duration.Microseconds())/1000),
		slog.String("client_ip", clientIP(r)),
	}
	if id, ok := userOf(ctx); ok {
		attrs = append(attrs, slog.String("user_id", id.String()))
	}
	slog.Default().LogAttrs(ctx, levelFor(status), "request", attrs...)
}

func nameSpanByRoute(span trace.Span, method, route string) {
	span.SetName(method + " " + route)
	replaceRawPathWithRoute(span, route)
}

func replaceRawPathWithRoute(span trace.Span, route string) {
	span.SetAttributes(semconv.HTTPRoute(route), semconv.URLPath(route))
}

func levelFor(status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status >= http.StatusBadRequest:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
