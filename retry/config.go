package retry

import (
	"context"
	"math"
	"math/rand/v2"
	"time"
)

const (
	defaultMaxAttempts  = 3
	defaultInitialDelay = 100 * time.Millisecond
	defaultMaxDelay     = 10 * time.Second
	defaultMultiplier   = 2.0
)

// Config controls retry behaviour. Use functional options (WithXxx) with
// Do or Run; zero values are replaced with safe defaults.
type Config struct {
	// MaxAttempts is the total number of calls including the initial one.
	// Values ≤ 0 default to 3.
	MaxAttempts int

	// InitialDelay is the wait time before the first retry.
	// Values ≤ 0 default to 100 ms.
	InitialDelay time.Duration

	// MaxDelay caps the computed delay between retries.
	// Values ≤ 0 default to 10 s.
	MaxDelay time.Duration

	// Multiplier controls exponential growth of the delay.
	// A multiplier of 1.0 gives constant delay. Values ≤ 0 default to 2.0.
	Multiplier float64

	// Jitter randomises the delay (uniform [0, computed delay]) to avoid
	// thundering-herd problems when many callers retry simultaneously.
	Jitter bool

	// IsRetryable determines whether a given error should be retried.
	// If nil, all non-nil errors are considered retryable.
	IsRetryable func(error) bool

	// OnRetry is called after each failed attempt, before the delay/sleep.
	// Receives the context, the 1-based attempt number that just failed,
	// and the error returned by that attempt.
	// If nil (the default), no callback is invoked.
	OnRetry func(ctx context.Context, attempt int, err error)

	// MaxElapsedTime is an overall wall-clock budget for all attempts and
	// backoff delays combined. When > 0, the retry loop stops once the budget
	// is exceeded and returns the last error. Zero (the default) means no
	// overall limit — only MaxAttempts and the context bound the loop.
	MaxElapsedTime time.Duration
}

// Option configures retry behaviour.
type Option func(*Config)

func buildConfig(opts []Option) Config {
	cfg := Config{
		MaxAttempts:  defaultMaxAttempts,
		InitialDelay: defaultInitialDelay,
		MaxDelay:     defaultMaxDelay,
		Multiplier:   defaultMultiplier,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultMaxAttempts
	}
	if cfg.InitialDelay <= 0 {
		cfg.InitialDelay = defaultInitialDelay
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = defaultMaxDelay
	}
	if cfg.Multiplier <= 0 {
		cfg.Multiplier = defaultMultiplier
	}
	return cfg
}

// computeDelay returns the delay for the given attempt number (1-indexed:
// attempt 1 is the first retry). The result is capped by MaxDelay and
// optionally jittered.
func computeDelay(cfg Config, attempt int) time.Duration {
	delay := float64(cfg.InitialDelay) * math.Pow(cfg.Multiplier, float64(attempt-1))
	if delay > float64(cfg.MaxDelay) {
		delay = float64(cfg.MaxDelay)
	}

	if cfg.Jitter {
		delay = rand.Float64() * delay
	}
	return time.Duration(delay)
}

// sleep blocks for duration d or until ctx is done, whichever comes first.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
