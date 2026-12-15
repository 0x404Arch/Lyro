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

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
	"github.com/0x404Arch/lyro/internal/logging"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// SongLookup resolves a raw YouTube or YouTube Music URL into a song and its
// lyrics.
type SongLookup interface {
	// Lookup validates rawURL and returns the song it identifies together with
	// the song's lyrics.
	Lookup(ctx context.Context, rawURL string) (application.LookupResult, error)
}

// LookupFactory builds a SongLookup on demand.
//
// The command validates its arguments and the URL before calling the factory,
// so missing configuration never masks a usage error. Tests inject a factory
// that returns a fake lookup instead of contacting a provider.
type LookupFactory func() (SongLookup, error)

// TUI runs the interactive interface. A non-empty initialURL starts a lookup
// immediately; an empty URL opens the URL input screen.
type TUI interface {
	Run(ctx context.Context, initialURL string) error
}

// TUIFactory builds the interactive interface on demand.
type TUIFactory func() (TUI, error)

// Options configures RunWithOptions.
type Options struct {
	// Lookup builds the lyrics lookup service on demand.
	Lookup LookupFactory
	// NewTUI builds the interactive interface. It is used only when
	// Interactive is true and --no-tui is not set.
	NewTUI TUIFactory
	// Interactive reports whether standard input and output are terminals.
	Interactive bool
}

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
// writing normal output to stdout and diagnostics to stderr. newLookup builds
// the lookup service only after the URL has been validated, so tests can inject
// a fake and missing configuration never masks a usage error. The returned
// value is the process exit code: 0 for success, 1 for runtime failures, and 2
// for invalid input.
//
// Run is the plain-text entry point. It never opens the interactive interface;
// use RunWithOptions with Interactive set to enable it.
func Run(ctx context.Context, args []string, newLookup LookupFactory, stdout, stderr io.Writer) int {
	return RunWithOptions(ctx, args, Options{Lookup: newLookup}, stdout, stderr)
}

// RunWithOptions executes the lyro command with the supplied options. It is the
// composition entry point for both plain-text and interactive output.
func RunWithOptions(ctx context.Context, args []string, opts Options, stdout, stderr io.Writer) int {
	logger, err := logging.FromEnv(stderr)
	if err != nil {
		writeError(stderr, newUsageError(
			"invalid "+logging.EnvLogLevel+": supported values are debug, info, warn, and error",
			err,
		))
		return exitUsage
	}

	cmd := NewRootCommandWithOptions(logger, opts, stdout, stderr)
	cmd.SetArgs(args)

	if err := cmd.ExecuteContext(ctx); err != nil {
		logger.Debug("command failed", "error", err)
		writeError(stderr, err)
		return exitCodeFor(err)
	}

	logger.Debug("command finished")
	return exitOK
}

// NewRootCommand builds the lyro root command from a logger and a lookup
// factory. It never enables the interactive interface.
func NewRootCommand(logger *slog.Logger, newLookup LookupFactory, stdout, stderr io.Writer) *cobra.Command {
	return NewRootCommandWithOptions(logger, Options{Lookup: newLookup}, stdout, stderr)
}

// NewRootCommandWithOptions builds the lyro root command from a logger and
// options.
func NewRootCommandWithOptions(logger *slog.Logger, opts Options, stdout, stderr io.Writer) *cobra.Command {
	var noTUI bool

	cmd := &cobra.Command{
		Use:   "lyro [youtube-music-url]",
		Short: "Read song lyrics in your terminal",
		Long: `Lyro validates a YouTube or YouTube Music URL, resolves the song with the
YouTube metadata provider, matches it on Genius, and shows the song metadata
followed by its lyrics.

With no URL, Lyro opens an interactive URL prompt. Run 'lyro <url>' to start the
interactive interface with a song already loading. Use --no-tui to print plain
text instead.`,
		Example: "  lyro https://music.youtube.com/watch?v=dQw4w9WgXcQ\n" +
			"  lyro",
		Args: func(_ *cobra.Command, args []string) error {
			return validateArgs(opts, noTUI, args)
		},
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if tuiEnabled(opts, noTUI) {
				return runTUI(cmd, opts, args)
			}
			if len(args) == 0 {
				return usageErrorf("expected a YouTube or YouTube Music URL")
			}

			return runLookup(cmd, logger, opts.Lookup, args[0])
		},
	}

	cmd.Flags().BoolVar(&noTUI, "no-tui", false, "print plain text instead of opening the interactive interface")

	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.CompletionOptions.DisableDefaultCmd = true
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return newUsageError(err.Error(), err)
	})

	return cmd
}

func tuiEnabled(opts Options, noTUI bool) bool {
	return opts.Interactive && opts.NewTUI != nil && !noTUI
}

func validateArgs(opts Options, noTUI bool, args []string) error {
	switch len(args) {
	case 0:
		if tuiEnabled(opts, noTUI) {
			return nil
		}

		return usageErrorf("expected a YouTube or YouTube Music URL")
	case 1:
		return nil
	default:
		return usageErrorf("expected exactly one URL, got %d arguments", len(args))
	}
}

func runTUI(cmd *cobra.Command, opts Options, args []string) error {
	var rawURL string
	if len(args) == 1 {
		rawURL = args[0]
		if _, err := domain.ParseVideoURL(rawURL); err != nil {
			return urlUsageError(err)
		}
	}

	if opts.NewTUI == nil {
		return errors.New("open tui: tui factory is not configured")
	}

	ui, err := opts.NewTUI()
	if err != nil {
		return fmt.Errorf("open tui: %w", err)
	}
	if ui == nil {
		return errors.New("open tui: tui factory returned no tui")
	}

	if err := ui.Run(cmd.Context(), rawURL); err != nil {
		return fmt.Errorf("open tui: %w", err)
	}

	return nil
}

func runLookup(cmd *cobra.Command, logger *slog.Logger, newLookup LookupFactory, rawURL string) error {
	// Validate the URL before constructing the lookup service so an invalid
	// URL is always a usage error, even when configuration is missing.
	if _, err := domain.ParseVideoURL(rawURL); err != nil {
		return urlUsageError(err)
	}

	if newLookup == nil {
		return errors.New("lookup song: lookup factory is not configured")
	}

	lookup, err := newLookup()
	if err != nil {
		return fmt.Errorf("lookup song: %w", err)
	}
	if lookup == nil {
		return errors.New("lookup song: lookup factory returned no lookup")
	}

	result, err := lookup.Lookup(cmd.Context(), rawURL)
	if err != nil {
		return lookupError(err)
	}

	logger.Info("song resolved", "video_id", result.Song.VideoID.String())
	logger.Info("lyrics retrieved",
		"source", result.Lyrics.Source,
		"lines", len(strings.Split(result.Lyrics.Text, "\n")),
	)

	if err := writeResult(cmd.OutOrStdout(), result); err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

// lookupError converts a lookup failure into a user-facing message. Other
// provider errors pass through because adapters already produce safe,
// contextual messages.
func lookupError(err error) error {
	switch {
	case errors.Is(err, domain.ErrAmbiguousSongMatch):
		return errors.New("multiple songs matched; refusing to guess")
	case errors.Is(err, domain.ErrLyricsNotFound):
		return errors.New("no lyrics found for that song")
	case errors.Is(err, domain.ErrSongNotFound):
		return errors.New("no song found for that video")
	case errors.Is(err, domain.ErrVideoUnavailable):
		return errors.New("video is unavailable; it may be private, age-restricted, or region-locked")
	case errors.Is(err, context.Canceled):
		return errors.New("song lookup canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("song lookup timed out")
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

// writeResult prints the resolved metadata, the lyrics source and the lyrics
// text, separated by one blank line.
func writeResult(w io.Writer, result application.LookupResult) error {
	if err := writeSong(w, result.Song); err != nil {
		return err
	}

	lyrics := sanitizeLyrics(result.Lyrics.Text)
	if lyrics == "" {
		return nil
	}

	if source := strings.TrimSpace(sanitizeField(result.Lyrics.Source)); source != "" {
		if _, err := io.WriteString(w, "Source: "+source+"\n"); err != nil {
			return err
		}
	}

	_, err := io.WriteString(w, "\n"+lyrics+"\n")
	return err
}

// sanitizeLyrics removes terminal control characters from externally supplied
// lyrics while preserving the line breaks readers expect. Escape sequences are
// dropped so provider text cannot alter the terminal.
func sanitizeLyrics(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")

	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n':
			b.WriteByte('\n')
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
			// Drop C0, DEL and C1 controls, including ESC.
		default:
			b.WriteRune(r)
		}
	}

	return strings.TrimRight(b.String(), "\n")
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
