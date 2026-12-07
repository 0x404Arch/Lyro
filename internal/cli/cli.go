// Package cli implements Lyro's command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/0x404Arch/lyro/internal/domain"
	"github.com/0x404Arch/lyro/internal/logging"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// SongResolver resolves a raw YouTube or YouTube Music URL into song metadata.
type SongResolver interface {
	// Resolve validates rawURL and returns the song metadata it identifies.
	Resolve(ctx context.Context, rawURL string) (domain.Song, error)
}

// ResolverFactory builds a SongResolver on demand.
//
// The command validates its arguments and the URL before calling the factory,
// so missing configuration never masks a usage error. Tests inject a factory
// that returns a fake resolver instead of contacting a provider.
type ResolverFactory func() (SongResolver, error)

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
// writing normal output to stdout and diagnostics to stderr. newResolver builds
// the metadata resolver only after the URL has been validated, so tests can
// inject a fake and missing configuration never masks a usage error. The
// returned value is the process exit code: 0 for success, 1 for runtime
// failures, and 2 for invalid input.
func Run(ctx context.Context, args []string, newResolver ResolverFactory, stdout, stderr io.Writer) int {
	logger, err := logging.FromEnv(stderr)
	if err != nil {
		writeError(stderr, newUsageError(
			"invalid "+logging.EnvLogLevel+": supported values are debug, info, warn, and error",
			err,
		))
		return exitUsage
	}

	cmd := NewRootCommand(logger, newResolver, stdout, stderr)
	cmd.SetArgs(args)

	if err := cmd.ExecuteContext(ctx); err != nil {
		logger.Debug("command failed", "error", err)
		writeError(stderr, err)
		return exitCodeFor(err)
	}

	logger.Debug("command finished")
	return exitOK
}

// NewRootCommand builds the lyro root command from a logger and a resolver
// factory.
func NewRootCommand(logger *slog.Logger, newResolver ResolverFactory, stdout, stderr io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lyro <youtube-music-url>",
		Short: "Resolve song metadata from a YouTube Music URL",
		Long: `Lyro validates a YouTube or YouTube Music URL, resolves the song with the
external yt-dlp executable, and prints the available metadata. Lyrics lookup
arrives in a later milestone.`,
		Example:       "  lyro https://music.youtube.com/watch?v=dQw4w9WgXcQ",
		Args:          validateArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLookup(cmd, logger, newResolver, args[0])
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

func runLookup(cmd *cobra.Command, logger *slog.Logger, newResolver ResolverFactory, rawURL string) error {
	// Validate the URL before constructing the resolver so an invalid URL is
	// always a usage error, even when configuration is missing.
	if _, err := domain.ParseVideoURL(rawURL); err != nil {
		return urlUsageError(err)
	}

	if newResolver == nil {
		return errors.New("resolve song: resolver factory is not configured")
	}

	resolver, err := newResolver()
	if err != nil {
		return fmt.Errorf("resolve song: %w", err)
	}
	if resolver == nil {
		return errors.New("resolve song: resolver factory returned no resolver")
	}

	song, err := resolver.Resolve(cmd.Context(), rawURL)
	if err != nil {
		return resolveError(err)
	}

	logger.Info("song resolved", "video_id", song.VideoID.String())
	if err := writeSong(cmd.OutOrStdout(), song); err != nil {
		return fmt.Errorf("write song: %w", err)
	}

	return nil
}

// resolveError converts a resolver failure into a user-facing message. Other
// provider errors pass through because adapters already produce safe,
// lowercase messages.
func resolveError(err error) error {
	switch {
	case errors.Is(err, domain.ErrSongNotFound):
		return errors.New("no song found for that video")
	case errors.Is(err, context.Canceled):
		return errors.New("song resolution canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("song resolution timed out")
	default:
		return err
	}
}

// writeSong prints the resolved metadata, one field per line. Optional fields
// are omitted when they are empty so the output stays readable.
func writeSong(w io.Writer, song domain.Song) error {
	lines := []string{"Title: " + sanitizeField(song.Title)}

	if artist := strings.TrimSpace(sanitizeField(song.Artist)); artist != "" {
		lines = append(lines, "Artist: "+artist)
	}
	if album := strings.TrimSpace(sanitizeField(song.Album)); album != "" {
		lines = append(lines, "Album: "+album)
	}
	if channel := strings.TrimSpace(sanitizeField(song.Channel)); channel != "" {
		lines = append(lines, "Channel: "+channel)
	}

	lines = append(lines,
		"Duration: "+formatDuration(song.Duration),
		"Video ID: "+song.VideoID.String(),
	)

	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}

// sanitizeField removes control characters from externally supplied metadata
// before it reaches the terminal. Line breaks and tabs become spaces so a title
// cannot inject extra output lines; other C0, DEL and C1 controls are dropped.
func sanitizeField(value string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return ' '
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}

		return r
	}, value)
}

// formatDuration renders a duration as m:ss under an hour and h:mm:ss at or
// over an hour. Negative values are treated as zero and sub-second precision is
// truncated.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}

	total := int64(d / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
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
