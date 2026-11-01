package gracefulshutdown

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/cyrus-wg/gx/logger"
)

// Shutdown runs the graceful-shutdown entries described by manager.
//
// The manager input is validated and normalized first:
//   - HardTimeout is reset to defaultHardTimeout when it is unset or invalid
//     (non-positive). The resulting value bounds the entire process via a
//     context deadline derived from ctx.
//   - Every entry with an empty Name is given a generated one of the form
//     "shutdown-<stage>-<inner_index>" so log output is always identifiable.
//
// OnShutdown is a list of stages that run sequentially: a stage only starts
// once the previous one has fully completed. The entries within a single stage
// run concurrently, each in its own goroutine. An entry never panics; if it
// returns a non-nil error, Shutdown terminates the process immediately via
// logger.Fatalw, so the failure surfaces as a single JSON log entry instead of
// a raw runtime crash dump.
//
// When the overall HardTimeout is reached, Shutdown stops: it never enters a
// further stage and bails out of the current one without waiting for in-flight
// entries, which keep running detached in the background.
func Shutdown(ctx context.Context, manager ShutdownManager) {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit

	logger.Infow(ctx, "Received shutdown signal", "signal", sig)
	if len(manager.OnShutdown) == 0 {
		logger.Info(ctx, "Shutdown call with no stages, stop immediately")
		return
	}

	hardTimeout := manager.HardTimeout
	if hardTimeout <= 0 {
		hardTimeout = defaultHardTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, hardTimeout)
	defer cancel()

	startTime := time.Now()
	logger.Infow(ctx, "Starting graceful shutdown", "hard_timeout_ms", hardTimeout.Milliseconds(), "stages", len(manager.OnShutdown))

	for stage, group := range manager.OnShutdown {
		if ctx.Err() != nil {
			logger.Warnw(ctx, "Graceful shutdown hard timeout reached, skipping remaining stages", "stage", stage, "duration_ms", time.Since(startTime).Milliseconds(), "error", ctx.Err())
			return
		}

		var wg sync.WaitGroup

		for innerIndex, entry := range group {
			entry := nameEntry(entry, stage, innerIndex)

			wg.Go(func() {
				if err := entry.shutdown(ctx); err != nil {
					logger.Fatalw(ctx, "Graceful shutdown entry failed", "stage", stage, "error", err)
				}
			})
		}

		doneCh := make(chan struct{})
		go func() {
			wg.Wait()
			close(doneCh)
		}()

		select {
		case <-ctx.Done():
			logger.Warnw(ctx, "Graceful shutdown hard timeout reached while running stage", "stage", stage, "duration_ms", time.Since(startTime).Milliseconds(), "error", ctx.Err())
			return
		case <-doneCh:
		}
	}

	logger.Infow(ctx, "Graceful shutdown completed", "duration_ms", msSince(startTime))
}

func nameEntry(entry ShutdownEntry, stage, innerIndex int) ShutdownEntry {
	switch e := entry.(type) {
	case HttpServerEntry:
		if e.Name == "" {
			e.Name = fmt.Sprintf("shutdown-%d-%d", stage, innerIndex)
		}
		return e
	case CleanupEntry:
		if e.Name == "" {
			e.Name = fmt.Sprintf("shutdown-%d-%d", stage, innerIndex)
		}
		return e
	default:
		return entry
	}
}
