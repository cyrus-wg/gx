package logger

import (
	"go.uber.org/zap"
)

type contextKey string

// requestIDKey is the context key under which the request ID is stored.
const requestIDKey contextKey = "request_id"

// traceIDKey is the context key under which the trace ID is stored.
const traceIDKey contextKey = "trace_id"

// ContextField describes a value to pull from the context and attach to each
// log entry. Key is the actual context key used with context.WithValue /
// ctx.Value, so it may be any comparable type (e.g. a user-defined
// contextKey), matching Go's recommendation to avoid plain-string keys. Label
// is the field name used in the emitted log entry.
type ContextField struct {
	// Key is the context key whose value is looked up via ctx.Value(Key).
	Key any

	// Label is the field name under which the value is logged. If empty, the
	// field is skipped.
	Label string
}

type Config struct {
	// DebugLogEnabled controls whether debug-level logging is enabled. If false, debug-level logs are dropped.
	DebugLogEnabled bool

	// RequestIDPrefix is prepended to IDs produced by GenerateRequestID.
	RequestIDPrefix string

	// FixedKeyValues are attached to every log entry emitted by this logger.
	FixedKeyValues map[string]any

	// ExtraFields lists context keys whose values are pulled from the
	// context and attached to each entry when present. Each entry pairs the
	// context key to look up with the label used in the log output.
	ExtraFields []ContextField

	// CallerSkip adds extra caller frames to skip. Most callers should leave
	// this at zero.
	CallerSkip int
}

type Logger struct {
	sugar           *zap.SugaredLogger
	debugLogEnabled bool
	requestIDPrefix string
	fixedKeyValues  map[string]any
	extraFields     []ContextField
}
