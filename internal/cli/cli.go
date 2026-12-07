// Package cli implements Lyro's command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/0x404Arch/lyro/internal/domain"
	"github.com/0x404Arch/lyro/internal/logging"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// UsageError marks a failure caused by invalid user input. Run maps it to exit
// code 2.
type UsageError struct {
	msg string
	err error
}

// Error returns the user-facing message.
func (e *UsageError) Error() string { return e.msg }

// Unwrap returns the underlying cause, if any.
func (e *UsageError) Unwrap() error { return e.err }

func usageErrorf(format string, args ...any) *UsageError {
	return &UsageError{msg: fmt.Sprintf(format, args...)}
}

func newUsageError(msg string, err error) *UsageError {
	return &UsageError{msg: msg, err: err}
}

// Run executes the lyro command with args (excluding the program name),
// writing normal output to stdout and diagnostics to stderr. The returned value
// is the process exit code: 0 for success, 1 for runtime failures, and 2 for
// invalid input.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	logger, err := logging.FromEnv(stderr)
	if err != nil {
		writeError(stderr, newUsageError(
			"invalid "+logging.EnvLogLevel+": supported values are debug, info, warn, and error",
			err,
		))
		return exitUsage
	}

	cmd := NewRootCommand(logger, stdout, stderr)
	cmd.SetArgs(args)

	if err := cmd.ExecuteContext(ctx); err != nil {
		logger.Debug("command failed", "error", err)
		writeError(stderr, err)
		return exitCodeFor(err)
	}

	logger.Debug("command finished")
	return exitOK
}

// NewRootCommand builds the lyro root command.
func NewRootCommand(logger *slog.Logger, stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lyro <youtube-music-url>",
		Short: "Look up a song from a YouTube Music URL",
		Long: `Lyro validates a YouTube or YouTube Music URL and prints the video it
identifies. Metadata and lyrics lookup arrive in a later milestone.`,
		Example:       "  lyro https://music.youtube.com/watch?v=dQw4w9WgXcQ",
		Args:          validateArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLookup(cmd, logger, args[0])
		},
	}

	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.CompletionOptions.DisableDefaultCmd = true
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return newUsageError(err.Error(), err)
	})

	return cmd
}

func validateArgs(_ *cobra.Command, args []string) error {
	switch len(args) {
	case 0:
		return usageErrorf("expected a YouTube or YouTube Music URL")
	case 1:
		return nil
	default:
		return usageErrorf("expected exactly one URL, got %d arguments", len(args))
	}
}

func runLookup(cmd *cobra.Command, logger *slog.Logger, rawURL string) error {
	id, err := domain.ParseVideoURL(rawURL)
	if err != nil {
		return urlUsageError(err)
	}

	logger.Info("video resolved", "video_id", id.String())
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Video ID: %s\n", id); err != nil {
		return fmt.Errorf("write video id: %w", err)
	}

	return nil
}

// urlUsageError converts a URL validation failure into a user-facing usage
// error. The raw URL is never included in the message.
func urlUsageError(err error) error {
	switch {
	case errors.Is(err, domain.ErrMissingVideoID):
		return newUsageError("the URL does not contain a video ID", err)
	case errors.Is(err, domain.ErrUnsupportedHost):
		return newUsageError("unsupported URL host; provide a YouTube or YouTube Music URL", err)
	case errors.Is(err, domain.ErrInvalidVideoID):
		return newUsageError("the URL contains an invalid video ID", err)
	default:
		return newUsageError("invalid YouTube URL", err)
	}
}

func exitCodeFor(err error) int {
	var usage *UsageError
	if errors.As(err, &usage) {
		return exitUsage
	}

	return exitFailure
}

// writeError renders err once at the command boundary. Usage errors also point
// the user at the help text. Write failures are ignored because stderr is the
// last reporting channel available.
func writeError(w io.Writer, err error) {
	_, _ = fmt.Fprintf(w, "Error: %s\n", err)

	var usage *UsageError
	if errors.As(err, &usage) {
		_, _ = fmt.Fprintln(w, "Run 'lyro --help' for usage.")
	}
}
