package observability

import (
	"log/slog"
	"os"
)

// Configure installs the process-wide structured logger used by the backend.
func Configure() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true,
	}))
	slog.SetDefault(logger)
}
