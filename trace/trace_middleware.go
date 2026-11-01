package trace

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cyrus-wg/gx/logger"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type TraceMiddlewareConfig struct {
	TraceIdHeaderKey            string
	TraceIdFunc                 func(r *http.Request) string
	BypassLoggingAndMetricPaths []string
	PrometheusRegistry          prometheus.Registerer
	PrometheusHistogramBuckets  []float64
}

type contextKey string

const traceMiddlewareInfoCtxKey contextKey = "traceMiddlewareInfo"

type traceMiddlewareInfo struct {
	traceId   string
	tracePath string
}

var defaultHttpLatencyBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.075, // fast requests
	0.1, 0.15, 0.2, 0.3, 0.5, 0.75, // where p90–p99 usually fall; 0.2/0.3/0.5 are common SLO thresholds
	1, 2.5, 5, 10, // slow tail and timeouts
}

func TraceMiddleware(config TraceMiddlewareConfig) func(next http.Handler) http.Handler {
	bypassPathSet := map[string]struct{}{}

	for _, path := range config.BypassLoggingAndMetricPaths {
		bypassPathSet[path] = struct{}{}
	}

	var requestLatency *prometheus.HistogramVec

	if reg := config.PrometheusRegistry; reg != nil {
		buckets := defaultHttpLatencyBuckets
		if len(config.PrometheusHistogramBuckets) > 0 {
			buckets = config.PrometheusHistogramBuckets
		}
		requestLatency = promauto.With(reg).NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "http_request_duration_seconds",
				Help:    "HTTP request latency in seconds",
				Buckets: buckets,
			},
			[]string{"method", "path", "status_code"},
		)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			startTime := time.Now()
			method := r.Method
			path := r.URL.RequestURI()
			requestId := logger.GenerateRequestID()
			traceId := ""

			if config.TraceIdHeaderKey != "" && r.Header.Get(config.TraceIdHeaderKey) != "" {
				traceId = r.Header.Get(config.TraceIdHeaderKey)
			} else if config.TraceIdFunc != nil {
				traceId = config.TraceIdFunc(r)
			}

			traceInfo := &traceMiddlewareInfo{
				traceId: traceId,
			}

			ctx := logger.SetRequestID(r.Context(), requestId)
			ctx = logger.SetTraceID(ctx, traceId)
			ctx = context.WithValue(ctx, traceMiddlewareInfoCtxKey, traceInfo)
			r = r.WithContext(ctx)

			_, bypass := bypassPathSet[path]

			if !bypass {
				logger.Infow(r.Context(), "Incoming request",
					"method", method,
					"path", path,
					"trace_id", traceId,
					"request_ip", getRealUserIP(r),
				)
			}

			rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)

			latency := time.Since(startTime)

			if !bypass {
				statusCode := strconv.Itoa(rw.status)
				if requestLatency != nil {
					requestLatency.WithLabelValues(method, traceInfo.tracePath, statusCode).Observe(latency.Seconds())
				}

				logger.Infow(r.Context(), "Request completed",
					"status_code", rw.status,
					"trace_path", traceInfo.tracePath,
					"latency_ms", float64(latency.Nanoseconds())/1e6,
				)
			}
		})
	}
}

func GetTraceId(ctx context.Context) (string, bool) {
	ti, ok := ctx.Value(traceMiddlewareInfoCtxKey).(*traceMiddlewareInfo)

	if !ok {
		return "", false
	}

	return ti.traceId, true
}

func GetTracePath(ctx context.Context) (string, bool) {
	ti, ok := ctx.Value(traceMiddlewareInfoCtxKey).(*traceMiddlewareInfo)

	if !ok {
		return "", false
	}

	return ti.tracePath, true
}

func SetTracePath(ctx context.Context, path string) bool {
	ti, ok := ctx.Value(traceMiddlewareInfoCtxKey).(*traceMiddlewareInfo)

	if !ok {
		return false
	}

	ti.tracePath = path
	return true
}

// responseWriter wraps http.ResponseWriter to capture the status code and the
// number of bytes written, so the completion log can report them. It forwards
// optional interfaces (http.Flusher, http.Hijacker) that handlers may rely on.
type responseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *responseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	return n, err
}

// Flush implements http.Flusher when the underlying writer supports it.
func (w *responseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the underlying ResponseWriter for http.ResponseController
func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func getRealUserIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		if len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}

	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	if xci := r.Header.Get("X-Client-IP"); xci != "" {
		return xci
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
