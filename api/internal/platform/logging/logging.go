// Package logging builds the app's slog logger.
package logging

import (
	"io"
	"log/slog"
)

// New returns a JSON logger in prod (for CloudWatch) and a text logger
// everywhere else (for humans in a terminal).
func New(w io.Writer, prod bool, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if prod {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}
