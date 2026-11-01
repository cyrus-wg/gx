package logger

import (
	"context"
	"sync/atomic"
)

// global holds the process-wide *Logger. It is stored in an atomic.Pointer so
// that InitGlobalLogger can replace it concurrently with in-flight log calls
// without data races.
var global atomic.Pointer[Logger]

func init() {
	InitGlobalLogger(Config{})
}

// InitGlobalLogger builds a new global logger from config and installs it
// atomically. Call it once at program start-up, before spawning goroutines
// that log — although replacing it later is race-free, doing so mid-flight can
// interleave configuration.
func InitGlobalLogger(config Config) {
	// The global wrapper functions add one frame between the user and the
	// instance method, so compensate for accurate caller info.
	config.CallerSkip++
	global.Store(NewLogger(config))
}

// SetGlobalLogger installs an already-constructed logger as the global one.
// Note: caller-skip is not adjusted, so the caller annotation may point one
// frame off when used through the package-level functions. Prefer
// InitGlobalLogger unless you specifically need to share an instance.
func SetGlobalLogger(l *Logger) {
	global.Store(l)
}

// L returns the current global *Logger. It never returns nil.
func L() *Logger {
	return global.Load()
}

func With(keysAndValues ...any) *Logger {
	return global.Load().With(keysAndValues...)
}

func Named(name string) *Logger {
	return global.Load().Named(name)
}

func Debug(ctx context.Context, args ...any) {
	global.Load().Debug(ctx, args...)
}

func Info(ctx context.Context, args ...any) {
	global.Load().Info(ctx, args...)
}

func Warn(ctx context.Context, args ...any) {
	global.Load().Warn(ctx, args...)
}

func Error(ctx context.Context, args ...any) {
	global.Load().Error(ctx, args...)
}

func Panic(ctx context.Context, args ...any) {
	global.Load().Panic(ctx, args...)
}

func Fatal(ctx context.Context, args ...any) {
	global.Load().Fatal(ctx, args...)
}

func Debugf(ctx context.Context, template string, args ...any) {
	global.Load().Debugf(ctx, template, args...)
}

func Infof(ctx context.Context, template string, args ...any) {
	global.Load().Infof(ctx, template, args...)
}

func Warnf(ctx context.Context, template string, args ...any) {
	global.Load().Warnf(ctx, template, args...)
}

func Errorf(ctx context.Context, template string, args ...any) {
	global.Load().Errorf(ctx, template, args...)
}

func Panicf(ctx context.Context, template string, args ...any) {
	global.Load().Panicf(ctx, template, args...)
}

func Fatalf(ctx context.Context, template string, args ...any) {
	global.Load().Fatalf(ctx, template, args...)
}

func Debugw(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Debugw(ctx, msg, keysAndValues...)
}

func Infow(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Infow(ctx, msg, keysAndValues...)
}

func Warnw(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Warnw(ctx, msg, keysAndValues...)
}

func Errorw(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Errorw(ctx, msg, keysAndValues...)
}

func Panicw(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Panicw(ctx, msg, keysAndValues...)
}

func Fatalw(ctx context.Context, msg string, keysAndValues ...any) {
	global.Load().Fatalw(ctx, msg, keysAndValues...)
}

func Flush() error {
	return global.Load().Flush()
}

func IsDebugEnabled() bool {
	return global.Load().IsDebugEnabled()
}

func GetRequestIDPrefix() string {
	return global.Load().GetRequestIDPrefix()
}

func GetFixedKeyValues() map[string]any {
	return global.Load().GetFixedKeyValues()
}

func GetExtraFields() []ContextField {
	return global.Load().GetExtraFields()
}

func GenerateRequestID() string {
	return global.Load().GenerateRequestID()
}

func SetRequestID(ctx context.Context, requestID string) context.Context {
	return global.Load().SetRequestID(ctx, requestID)
}

func GetRequestID(ctx context.Context) string {
	return global.Load().GetRequestID(ctx)
}

func SetTraceID(ctx context.Context, traceID string) context.Context {
	return global.Load().SetTraceID(ctx, traceID)
}

func GetTraceID(ctx context.Context) string {
	return global.Load().GetTraceID(ctx)
}

func GetExtraKeyValuePairs(ctx context.Context) map[string]any {
	return global.Load().GetExtraKeyValuePairs(ctx)
}
