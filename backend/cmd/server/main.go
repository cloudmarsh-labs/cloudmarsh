package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"lakehouse-platform/backend/cmd"
	"lakehouse-platform/backend/internal/observability"
)

func main() {
	observability.Configure()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cmd.ExecuteContext(ctx); err != nil {
		slog.Error("backend command failed", "error", err)
		os.Exit(1)
	}
}
