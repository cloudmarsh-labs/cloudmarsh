package cmd

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

const gracefulShutdownTimeout = 45 * time.Second

func serveHTTPUntilShutdown(
	ctx context.Context,
	server *http.Server,
	listener net.Listener,
	timeout time.Duration,
) error {
	serveError := make(chan error, 1)
	go func() {
		serveError <- server.Serve(listener)
	}()

	select {
	case err := <-serveError:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		_ = server.Close()
	}
	serveErr := <-serveError
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(shutdownErr, serveErr)
}

func waitForShutdown(
	ctx context.Context,
	waiters ...func(context.Context) error,
) error {
	var waitGroup sync.WaitGroup
	errorsByWaiter := make(chan error, len(waiters))
	for _, wait := range waiters {
		if wait == nil {
			continue
		}
		wait := wait
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			errorsByWaiter <- wait(ctx)
		}()
	}
	waitGroup.Wait()
	close(errorsByWaiter)
	var result error
	for err := range errorsByWaiter {
		result = errors.Join(result, err)
	}
	return result
}
