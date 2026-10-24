package track

import (
	"context"
	"runtime"
	"time"

	"github.com/cyrus-wg/gx/logger"
)

// TrackTimeAt captures the start time and starting caller, returning a "stop"
// closure. Calling the closure records the end time and stopping caller and
// returns a fully-populated TrackTimeResult.
//
// The closure is reusable: every call measures elapsed time from the single
// start captured here. It takes its own stopCtx so a later stop (e.g. an async
// job after the start context is done) can pass a live context. The optional
// endSkipFrames (first value only, default 0) skips extra stack frames so the
// stopping caller resolves to the real caller when stop runs via a wrapper.
func TrackTimeAt(ctx context.Context, options ...TrackTimeOptions) func(stopCtx context.Context, endSkipFrames ...int) TrackTimeResult {
	start := time.Now()

	var op TrackTimeOptions
	if len(options) > 0 {
		op = options[0]
	}

	// +1 moves past TrackTimeAt's own frame to the caller that started tracking.
	// op.StartSkipFrames lets the caller skip further up for wrapper helpers.
	startFile, startFunction, startLine := resolveCaller(ctx, op.StartSkipFrames+1)

	return func(stopCtx context.Context, endSkipFrames ...int) TrackTimeResult {
		end := time.Now()

		endSkip := 0
		if len(endSkipFrames) > 0 {
			endSkip = endSkipFrames[0]
		}

		// +1 moves past the stop closure's own frame to the caller that stopped
		// tracking. endSkip lets the caller skip further up for wrapper helpers.
		// stopCtx is used (not the start context) so the resolution happens under
		// the context that is live when the closure is invoked.
		endFile, endFunction, endLine := resolveCaller(stopCtx, endSkip+1)

		return TrackTimeResult{
			Indicator:     op.Indicator,
			StartTime:     start,
			EndTime:       end,
			DurationMS:    durationMS(end.Sub(start)),
			StartFile:     startFile,
			StartFunction: startFunction,
			StartLine:     startLine,
			EndFile:       endFile,
			EndFunction:   endFunction,
			EndLine:       endLine,
			Extra:         op.Extra,
		}
	}
}

type TrackTimeOptions struct {
	// StartSkipFrames is the number of additional stack frames to skip when
	// resolving the caller that started tracking. Use it when TrackTimeAt is
	// invoked from a wrapper/helper and you want the start caller information to
	// point at the real caller rather than the wrapper. Defaults to 0.
	StartSkipFrames int

	// Extra is any additional data to include in the TrackTimeResult. This can be
	// used to pass context-specific information that may be useful for logging or
	// analysis.
	Extra any

	// Indicator is an optional string to identify the tracked operation. This can
	// be used to differentiate between different tracked operations in logs or
	// metrics.
	Indicator string
}

type TrackTimeResult struct {
	Indicator     string
	StartTime     time.Time
	EndTime       time.Time
	DurationMS    float64
	StartFile     string
	StartFunction string
	StartLine     int
	EndFile       string
	EndFunction   string
	EndLine       int
	Extra         any
}

// resolveCaller returns the file, function name and line of the frame skip
// levels above resolveCaller's immediate caller. On failure it logs a warning
// and returns zero values (with an "unknown" function name) so tracking still
// yields a usable TrackTimeResult.
func resolveCaller(ctx context.Context, skip int) (string, string, int) {

	// +1 skips resolveCaller's own frame so skip is relative to its caller.
	pc, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		logger.Warn(ctx, "track: failed to resolve runtime caller")
		return "", "", 0
	}

	var function = ""

	// Guard against a nil *Func before dereferencing.
	if fn := runtime.FuncForPC(pc); fn != nil {
		function = fn.Name()
	}

	return file, function, line
}

// durationMS converts a duration to milliseconds, preserving sub-millisecond
// precision.
func durationMS(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
