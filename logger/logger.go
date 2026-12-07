package logger

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// NewLogger builds a Logger from config. It panics only if zap itself fails to
// build, which indicates a programming error (e.g. an invalid output path).
func NewLogger(config Config) *Logger {
	zapConfig := zap.NewProductionConfig()

	if config.DebugLogEnabled {
		zapConfig.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	}

	zapConfig.EncoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder
	zapConfig.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	zapConfig.EncoderConfig.TimeKey = "@timestamp"
	zapConfig.EncoderConfig.MessageKey = "message"

	// One wrapper frame (Logger.X or the package-level X) sits between the
	// user's call site and zap, so skip it plus any caller-requested frames.
	built, err := zapConfig.Build(zap.AddCallerSkip(1 + config.CallerSkip))
	if err != nil {
		panic(fmt.Errorf("logger: failed to build logger: %w", err))
	}

	return &Logger{
		sugar:           built.Sugar(),
		debugLogEnabled: config.DebugLogEnabled,
		requestIDPrefix: config.RequestIDPrefix,
		fixedKeyValues:  config.FixedKeyValues,
		extraFields:     config.ExtraFields,
	}
}

// With returns a child logger that includes the supplied key-value pairs on
// every entry. The parent is unaffected. keysAndValues follows the same
// alternating key/value convention as the *w methods.
func (l *Logger) With(keysAndValues ...any) *Logger {
	if len(keysAndValues) == 0 {
		return l
	}
	clone := *l
	clone.sugar = l.sugar.With(keysAndValues...)
	return &clone
}

// Named adds a sub-scope name to the logger, appended with a dot separator.
func (l *Logger) Named(name string) *Logger {
	clone := *l
	clone.sugar = l.sugar.Named(name)
	return &clone
}

func (l *Logger) Debug(ctx context.Context, args ...any) {
	l.sugar.Debugw(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Info(ctx context.Context, args ...any) {
	l.sugar.Infow(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Warn(ctx context.Context, args ...any) {
	l.sugar.Warnw(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Error(ctx context.Context, args ...any) {
	l.sugar.Errorw(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Panic(ctx context.Context, args ...any) {
	l.sugar.Panicw(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Fatal(ctx context.Context, args ...any) {
	l.sugar.Fatalw(fmt.Sprint(args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Debugf(ctx context.Context, template string, args ...any) {
	l.sugar.Debugw(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Infof(ctx context.Context, template string, args ...any) {
	l.sugar.Infow(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Warnf(ctx context.Context, template string, args ...any) {
	l.sugar.Warnw(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Errorf(ctx context.Context, template string, args ...any) {
	l.sugar.Errorw(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Panicf(ctx context.Context, template string, args ...any) {
	l.sugar.Panicw(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Fatalf(ctx context.Context, template string, args ...any) {
	l.sugar.Fatalw(fmt.Sprintf(template, args...), l.combineAttributes(ctx)...)
}

func (l *Logger) Debugw(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Debugw(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Infow(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Infow(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Warnw(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Warnw(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Errorw(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Errorw(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Panicw(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Panicw(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Fatalw(ctx context.Context, msg string, keysAndValues ...any) {
	l.sugar.Fatalw(msg, l.combineAttributes(ctx, keysAndValues...)...)
}

func (l *Logger) Flush() error {
	return l.sugar.Sync()
}

func (l *Logger) IsDebugEnabled() bool {
	return l.debugLogEnabled
}

func (l *Logger) GetRequestIDPrefix() string {
	return l.requestIDPrefix
}

func (l *Logger) GetFixedKeyValues() map[string]any {
	return l.fixedKeyValues
}

func (l *Logger) GetExtraFields() []ContextField {
	return l.extraFields
}

// GenerateRequestID generates a new request ID, which is a UUIDv4 with the configured prefix.
func (l *Logger) GenerateRequestID() string {
	return l.requestIDPrefix + uuid.NewString() + "_" + fmt.Sprint(time.Now().UnixMilli())
}

// SetRequestID returns a new context with the given request ID set. This is used to propagate the request ID through the call chain.
func (l *Logger) SetRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

func (l *Logger) GetRequestID(ctx context.Context) string {
	if requestID, ok := ctx.Value(requestIDKey).(string); ok {
		return requestID
	}
	return ""
}

// SetTraceID returns a new context with the given trace ID set. This is used to
// propagate the trace ID through the call chain so logs can be correlated
// across the request flow.
func (l *Logger) SetTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

func (l *Logger) GetTraceID(ctx context.Context) string {
	if traceID, ok := ctx.Value(traceIDKey).(string); ok {
		return traceID
	}
	return ""
}

func (l *Logger) GetExtraKeyValuePairs(ctx context.Context) map[string]any {
	if len(l.extraFields) == 0 {
		return make(map[string]any)
	}

	extra := make(map[string]any, len(l.extraFields))
	for _, field := range l.extraFields {
		if field.Label == "" {
			continue
		}
		if value := ctx.Value(field.Key); value != nil {
			extra[field.Label] = value
		}
	}

	return extra
}

const (
	requestIdLogKey = "app." + string(requestIDKey)
	traceIdLogKey   = "app." + string(traceIDKey)
	labelsLogKey    = "app.labels"
)

func (l *Logger) combineAttributes(ctx context.Context, keysAndValues ...any) []any {
	combined := make([]any, 0, len(keysAndValues)+3)

	labels := make(map[string]any, len(l.fixedKeyValues)+len(l.extraFields)+2)
	maps.Copy(labels, l.fixedKeyValues)
	maps.Copy(labels, l.GetExtraKeyValuePairs(ctx))

	if requestID := l.GetRequestID(ctx); requestID != "" {
		combined = append(combined, requestIdLogKey, requestID)
		labels[string(requestIDKey)] = requestID
	}
	if traceID := l.GetTraceID(ctx); traceID != "" {
		combined = append(combined, traceIdLogKey, traceID)
		labels[string(traceIDKey)] = traceID
	}

	combined = append(combined, labelsLogKey, labels)
	combined = append(combined, keysAndValues...)
	return combined
}
