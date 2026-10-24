package middleware

import (
	"maps"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/cyrus-wg/gx/logger"
	"github.com/cyrus-wg/gx/pattern"
)

// RequestMiddleware returns a standard net/http middleware (func(http.Handler) http.Handler)
// that instruments every incoming request. For each request it:
//
//   - Generates a unique request ID and stores it in the request context
//     (retrievable via logger.GetRequestID), so all logs within the request
//     can be correlated.
//   - Optionally logs a one-line "Incoming request" entry with basic request
//     details and/or caller-supplied extra fields (see RequestMiddlewareConfig).
//   - Wraps the ResponseWriter to capture the status code and bytes written,
//     and optionally logs a "Request completed" entry with status, size and
//     latency once the downstream handler returns.
//   - Skips logging for requests matching any BypassLogging rule (useful for
//     noisy endpoints such as health checks). The request ID is still set even
//     when logging is bypassed.
//
// Usage:
//
//	mw := middleware.RequestMiddleware(middleware.RequestMiddlewareConfig{
//	    RequestBriefLogging: true,
//	    LogCompleteTime:     true,
//	    ExtraRequestInfoLog: func(r *http.Request) map[string]string {
//	        return map[string]string{"trace_id": r.Header.Get("X-Trace-Id")}
//	    },
//	    BypassLogging: []middleware.BypassRequestLogging{
//	        {Path: "/health", Methods: "GET"},
//	        {Path: "/static/**"},                      // Ant-style pattern
//	        {Path: `^/metrics`, IsRegex: true},        // regex pattern
//	    },
//	})
//
//	// net/http
//	http.Handle("/", mw(myHandler))
//
//	// chi / mux routers
//	router.Use(mw)
func RequestMiddleware(config RequestMiddlewareConfig) func(next http.Handler) http.Handler {
	compiledBypassList := compileBypassPatterns(config.BypassLogging)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			startTime := time.Now()

			requestId := logger.GenerateRequestID()
			r = r.WithContext(logger.SetRequestID(r.Context(), requestId))

			shouldSkipLogging := shouldBypassMiddlewareLogging(compiledBypassList, r.URL.Path, r.Method)

			if !shouldSkipLogging && (config.RequestBriefLogging || config.ExtraRequestInfoLog != nil) {
				requestInfo := map[string]string{}

				if config.RequestBriefLogging {
					requestInfo["method"] = r.Method
					requestInfo["url"] = r.URL.String()
					requestInfo["path"] = r.URL.Path
					requestInfo["query"] = r.URL.RawQuery
					requestInfo["user_ip"] = getRealUserIP(r)
				}

				if config.ExtraRequestInfoLog != nil {
					maps.Copy(requestInfo, config.ExtraRequestInfoLog(r))
				}

				logger.Infow(r.Context(), "Incoming request", "request_info", requestInfo)
			}

			rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)

			latency := time.Since(startTime)
			if config.LogCompleteTime && !shouldSkipLogging {
				logger.Infow(r.Context(), "Request completed",
					"status_code", rw.status,
					"response_bytes", rw.written,
					"latency_ms", float64(latency.Microseconds())/1000.0,
				)
			}
		})
	}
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

// RequestMiddlewareConfig controls what RequestMiddleware logs and which
// requests are exempt from logging. All fields are optional; the zero value
// disables all logging while still assigning a request ID to every request.
type RequestMiddlewareConfig struct {
	// RequestBriefLogging, when true, emits an "Incoming request" log at the
	// start of each request containing the method, full URL, path, raw query
	// string and the resolved client IP (see getRealUserIP).
	RequestBriefLogging bool

	// ExtraRequestInfoLog, when non-nil, is called at the start of each request
	// (unless logging is bypassed) and its returned key/value pairs are merged
	// into the incoming-request log. Use it to attach custom fields.
	ExtraRequestInfoLog func(r *http.Request) map[string]string

	// LogCompleteTime, when true, emits a "Request completed" log after the
	// downstream handler finishes, reporting the status code, response size in
	// bytes and latency in milliseconds.
	LogCompleteTime bool

	// BypassLogging lists rules for requests that should NOT be logged (e.g.
	// health checks, metrics, static assets). A request is skipped when it
	// matches any rule. See BypassRequestLogging for matching semantics.
	BypassLogging []BypassRequestLogging
}

// responseWriter wraps http.ResponseWriter to capture the status code and the
// number of bytes written, so the completion log can report them. It forwards
// optional interfaces (http.Flusher, http.Hijacker) that handlers may rely on.
type responseWriter struct {
	http.ResponseWriter
	status      int
	written     int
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
	w.written += n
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

type BypassRequestLogging struct {
	Path    string
	Methods string         // Comma-separated methods (e.g., "GET,POST"), empty means all methods
	IsRegex bool           // If true, Path is treated as a regex pattern; otherwise Ant-style pattern
	regex   *regexp.Regexp // Pre-compiled regex (internal use)
}

// compileBypassPatterns pre-compiles regex patterns automatically.
// This is called internally when middleware is initialized.
func compileBypassPatterns(patterns []BypassRequestLogging) []BypassRequestLogging {
	compiled := make([]BypassRequestLogging, len(patterns))
	for i, p := range patterns {
		compiled[i] = p
		if p.IsRegex {
			if re, err := pattern.Compile(p.Path); err == nil {
				compiled[i].regex = re
			}
		}
	}
	return compiled
}

func shouldBypassMiddlewareLogging(bypassList []BypassRequestLogging, path string, method string) bool {
	for _, bypass := range bypassList {
		if !matchMethod(bypass.Methods, method) {
			continue
		}

		if bypass.IsRegex {
			if matchRegex(&bypass, path) {
				return true
			}
		} else {
			if pattern.MatchAnt(bypass.Path, path) {
				return true
			}
		}
	}

	return false
}

// matchMethod checks if the request method matches the allowed methods.
// Empty methods string means all methods are allowed.
func matchMethod(methods string, method string) bool {
	if methods == "" {
		return true
	}

	// Fast path for single method (no comma)
	if !strings.Contains(methods, ",") {
		return strings.EqualFold(strings.TrimSpace(methods), method)
	}

	// Split and check each method
	for m := range strings.SplitSeq(methods, ",") {
		if strings.EqualFold(strings.TrimSpace(m), method) {
			return true
		}
	}
	return false
}

// matchRegex matches path against a regex pattern
// Uses pre-compiled regex if available, otherwise compiles on the fly
func matchRegex(bypass *BypassRequestLogging, path string) bool {
	// Use pre-compiled regex if available
	if bypass.regex != nil {
		return bypass.regex.MatchString(path)
	}

	// Compile regex on the fly if not pre-compiled (fallback)
	return pattern.MatchRegex(bypass.Path, path)
}
