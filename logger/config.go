package logger

import (
	"go.uber.org/zap"
)

type contextKey string

// requestIDKey is the context key under which the request ID is stored.
const requestIDKey contextKey = "request_id"

type Config struct {
	// DebugLogEnabled controls whether debug-level logging is enabled. If false, debug-level logs are dropped.
	DebugLogEnabled bool

	// RequestIDPrefix is prepended to IDs produced by GenerateRequestID.
	RequestIDPrefix string

	// FixedKeyValues are attached to every log entry emitted by this logger.
	FixedKeyValues map[string]any

	// ExtraFields lists context keys whose values are pulled from the
	// context and attached to each entry when present.
	ExtraFields []string

	// CallerSkip adds extra caller frames to skip. Most callers should leave
	// this at zero.
	CallerSkip int
}

type Logger struct {
	sugar           *zap.SugaredLogger
	debugLogEnabled bool
	requestIDPrefix string
	fixedKeyValues  map[string]any
	extraFields     []string
}
