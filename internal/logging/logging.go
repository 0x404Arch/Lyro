// Package logging constructs Lyro's structured operational logger.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// EnvLogLevel names the environment variable that overrides the default log
// level.
const EnvLogLevel = "LYRO_LOG_LEVEL"

// DefaultLevel is used when EnvLogLevel is unset or empty. It is intentionally
// quiet so successful command output is not mixed with diagnostics.
const DefaultLevel = slog.LevelWarn

// ParseLevel converts a textual log level into a slog.Level.
//
// The empty string yields DefaultLevel. Otherwise the value must be one of
// "debug", "info", "warn", or "error", matched case-insensitively.
func ParseLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return DefaultLevel, nil
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return DefaultLevel, fmt.Errorf("logging: invalid log level %q: want debug, info, warn, or error", value)
	}
}

// New returns a text-format logger that writes to w and emits records at or
// above level.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

// FromEnv returns a logger that writes to w using the level from EnvLogLevel.
func FromEnv(w io.Writer) (*slog.Logger, error) {
	level, err := ParseLevel(os.Getenv(EnvLogLevel))
	if err != nil {
		return nil, err
	}

	return New(w, level), nil
}
