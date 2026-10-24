package gracefulshutdown

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/cyrus-wg/gx/logger"
)

const defaultHardTimeout = 30 * time.Second

type ShutdownEntry interface {
	shutdown(ctx context.Context) error
}

type ShutdownManager struct {
	HardTimeout time.Duration
	OnShutdown  [][]ShutdownEntry
}

type HttpServerEntry struct {
	Name   string
	Server *http.Server
}

func (e HttpServerEntry) shutdown(ctx context.Context) error {
	startTime := time.Now()
	logger.Infow(ctx, "Stopping http server", "name", e.Name)

	errCh := make(chan error, 1)
	go func() {

		defer func() {
			if r := recover(); r != nil {
				errCh <- fmt.Errorf("panic: %v", r)
			}
		}()
		errCh <- e.Server.Shutdown(ctx)
	}()

	select {
	case <-ctx.Done():
		logger.Warnw(ctx, "Graceful shutdown hard timeout reached while stopping http server", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds(), "error", ctx.Err())
		return nil
	case err := <-errCh:
		if err != nil {
			logger.Errorw(ctx, "Error occurred while stopping http server", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds(), "error", err)
			return fmt.Errorf("error occurred while stopping http server(%s): %w", e.Name, err)
		}
		logger.Infow(ctx, "Http server stopped", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds())
		return nil
	}
}

type CleanupFunc func(ctx context.Context) error

type CleanupEntry struct {
	Name string
	Fn   CleanupFunc
}

func (e CleanupEntry) shutdown(ctx context.Context) error {
	startTime := time.Now()
	logger.Infow(ctx, "Running cleanup function", "name", e.Name)

	errCh := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				errCh <- fmt.Errorf("panic: %v", r)
			}
		}()
		errCh <- e.Fn(ctx)
	}()

	select {
	case <-ctx.Done():
		logger.Warnw(ctx, "Graceful shutdown hard timeout reached while running cleanup function", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds(), "error", ctx.Err())
		return nil
	case err := <-errCh:
		if err != nil {
			logger.Errorw(ctx, "Error occurred while running cleanup function", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds(), "error", err)
			return fmt.Errorf("error occurred while running cleanup function(%s): %w", e.Name, err)
		}
		logger.Infow(ctx, "Cleanup function completed", "name", e.Name, "duration_ms", time.Since(startTime).Milliseconds())
		return nil
	}
}
