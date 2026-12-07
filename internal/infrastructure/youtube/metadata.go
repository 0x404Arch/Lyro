// Package youtube implements Lyro's YouTube metadata provider using the
// external yt-dlp executable.
//
// Lyro deliberately does not use the YouTube Data API. No Google API key or
// project quota is required. yt-dlp must be installed by the user and available
// on PATH; it is treated as an untrusted external process boundary.
package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	// defaultBinary is the executable looked up on PATH unless overridden by
	// the internal test constructor.
	defaultBinary = "yt-dlp"

	// defaultTimeout bounds one yt-dlp extraction when the caller supplies a
	// context without an earlier deadline.
	defaultTimeout = 30 * time.Second

	// waitDelay bounds how long Wait waits for inherited I/O pipes after the
	// process exits or is killed.
	waitDelay = 2 * time.Second

	// maxOutputBytes bounds the JSON captured from stdout. One extra byte is
	// captured so an oversized payload is detectable without buffering it all.
	maxOutputBytes = 8 << 20 // 8 MiB

	// maxErrorBytes bounds captured stderr. Stderr is never shown to users.
	maxErrorBytes = 64 << 10 // 64 KiB
)

var (
	// ErrExecutableNotFound indicates that the yt-dlp executable could not be
	// found or started.
	ErrExecutableNotFound = errors.New("yt-dlp executable not found")

	// ErrExtractionFailed indicates that yt-dlp started but did not complete
	// successfully. The child's stderr is never included in the error.
	ErrExtractionFailed = errors.New("yt-dlp extraction failed")

	// ErrInvalidResponse indicates that the extracted output could not be
	// trusted as exactly one valid song.
	ErrInvalidResponse = errors.New("invalid youtube metadata")
)

// commandRunner executes an external command with an argument vector.
//
// It exists so unit tests can exercise the adapter without requiring yt-dlp or
// network access. Production uses execRunner.
type commandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)
}

// MetadataProvider resolves YouTube video IDs into songs by invoking yt-dlp.
//
// The provider maps the video id, title, channel (falling back to uploader) and
// duration fields into domain.Song. Song.Artist and Song.Album are left empty
// because yt-dlp does not reliably identify the performing artist.
type MetadataProvider struct {
	binary  string
	timeout time.Duration
	runner  commandRunner
}

var _ application.MetadataProvider = (*MetadataProvider)(nil)

// NewMetadataProvider constructs a provider that invokes yt-dlp from PATH. It
// performs no environment lookup and requires no credential.
func NewMetadataProvider() *MetadataProvider {
	return newMetadataProvider(defaultBinary, defaultTimeout, execRunner{})
}

// newMetadataProvider constructs a provider with explicit process settings. It
// is unexported so the public API stays minimal while tests can inject a fake
// runner and a short timeout.
func newMetadataProvider(binary string, timeout time.Duration, runner commandRunner) *MetadataProvider {
	binary = strings.TrimSpace(binary)
	if binary == "" {
		binary = defaultBinary
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if runner == nil {
		runner = execRunner{}
	}

	return &MetadataProvider{
		binary:  binary,
		timeout: timeout,
		runner:  runner,
	}
}

// Song resolves the song metadata for id.
//
// An empty ID fails before any process is started. The caller's context is
// wrapped with the provider timeout, and cancellation or deadline errors are
// returned directly so callers can branch with errors.Is.
func (p *MetadataProvider) Song(ctx context.Context, id domain.VideoID) (domain.Song, error) {
	if id == "" {
		return domain.Song{}, fmt.Errorf("youtube song: %w", domain.ErrInvalidVideoID)
	}
	if err := ctx.Err(); err != nil {
		return domain.Song{}, fmt.Errorf("youtube song: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	stdout, _, err := p.runner.Run(ctx, p.binary, extractionArgs(id)...)

	// A killed child reports an exit signal, not a context error. Check the
	// context explicitly so cancellation and timeouts keep their identity.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return domain.Song{}, fmt.Errorf("youtube song: %w", ctxErr)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return domain.Song{}, fmt.Errorf("youtube song: %w", err)
	}
	if err != nil {
		return domain.Song{}, extractionError(err)
	}

	if len(stdout) > maxOutputBytes {
		return domain.Song{}, fmt.Errorf(
			"youtube song: output exceeds %d bytes: %w",
			maxOutputBytes, ErrInvalidResponse,
		)
	}

	return decodeSong(id, stdout)
}

// extractionArgs builds the deterministic yt-dlp invocation. The URL is
// reconstructed from the validated video ID so playlist, tracking and other
// user-supplied query data never reach the child process.
func extractionArgs(id domain.VideoID) []string {
	return []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"--dump-single-json",
		"--",
		canonicalWatchURL(id),
	}
}

// canonicalWatchURL builds a YouTube watch URL from a validated video ID.
func canonicalWatchURL(id domain.VideoID) string {
	u := url.URL{
		Scheme: "https",
		Host:   "www.youtube.com",
		Path:   "/watch",
	}
	query := u.Query()
	query.Set("v", id.String())
	u.RawQuery = query.Encode()

	return u.String()
}

// extractionError classifies a failed process without exposing its stderr.
func extractionError(err error) error {
	if isMissingExecutable(err) {
		return fmt.Errorf("youtube song: %w: %w", ErrExecutableNotFound, err)
	}

	return fmt.Errorf("youtube song: %w: %w", ErrExtractionFailed, err)
}

// isMissingExecutable reports whether err means the binary was not found. A
// bare name produces *exec.Error wrapping exec.ErrNotFound, while an explicit
// path produces *fs.PathError wrapping fs.ErrNotExist.
func isMissingExecutable(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

// decodeSong maps the yt-dlp JSON object into a domain song.
func decodeSong(id domain.VideoID, body []byte) (domain.Song, error) {
	var payload struct {
		ID       string   `json:"id"`
		Title    string   `json:"title"`
		Channel  string   `json:"channel"`
		Uploader string   `json:"uploader"`
		Duration *float64 `json:"duration"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return domain.Song{}, fmt.Errorf("youtube song: decode response: %w", ErrInvalidResponse)
	}

	if payload.ID == "" || payload.ID != id.String() {
		return domain.Song{}, fmt.Errorf(
			"youtube song: response id does not match request: %w",
			ErrInvalidResponse,
		)
	}

	title := strings.TrimSpace(payload.Title)
	if title == "" {
		return domain.Song{}, fmt.Errorf("youtube song: response title is blank: %w", ErrInvalidResponse)
	}

	duration, err := parseDuration(payload.Duration)
	if err != nil {
		return domain.Song{}, fmt.Errorf("youtube song: %w: %w", ErrInvalidResponse, err)
	}

	channel := strings.TrimSpace(payload.Channel)
	if channel == "" {
		channel = strings.TrimSpace(payload.Uploader)
	}

	return domain.Song{
		VideoID:  id,
		Title:    title,
		Channel:  channel,
		Duration: duration,
	}, nil
}

// parseDuration converts yt-dlp's duration in seconds into time.Duration. A
// missing or negative duration is rejected rather than rendered as 0:00.
func parseDuration(seconds *float64) (time.Duration, error) {
	if seconds == nil {
		return 0, errors.New("duration is missing")
	}

	value := *seconds
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, errors.New("duration is not finite")
	}
	if value < 0 {
		return 0, errors.New("duration is negative")
	}
	const maxSeconds = float64(math.MaxInt64) / float64(time.Second)
	if value >= maxSeconds {
		return 0, errors.New("duration overflows")
	}

	return time.Duration(value * float64(time.Second)), nil
}

// execRunner runs a command with bounded capture and a scrubbed environment.
type execRunner struct{}

// Run implements commandRunner using os/exec. It never uses a shell.
func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = waitDelay
	cmd.Env = filterEnv(os.Environ())
	cmd.Stdin = nil

	var stdout, stderr boundedBuffer
	stdout.limit = maxOutputBytes + 1
	stderr.limit = maxErrorBytes
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	return stdout.Bytes(), stderr.Bytes(), err
}

// boundedBuffer keeps at most limit bytes and silently discards the rest. It
// must never return an error on overflow, otherwise the child can block on a
// full pipe.
type boundedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

// Write implements io.Writer.
func (b *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)

	remaining := b.limit - b.buffer.Len()
	if remaining <= 0 {
		return n, nil
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	_, _ = b.buffer.Write(p)

	return n, nil
}

// Bytes returns the captured prefix.
func (b *boundedBuffer) Bytes() []byte {
	return b.buffer.Bytes()
}

// allowedEnvKeys is the minimal child environment. It keeps the variables
// yt-dlp needs to find itself, write temporary files, negotiate TLS and honour
// proxies, while withholding application secrets such as GENIUS_TOKEN.
var allowedEnvKeys = map[string]struct{}{
	"PATH":             {},
	"HOME":             {},
	"USERPROFILE":      {},
	"TMPDIR":           {},
	"TEMP":             {},
	"TMP":              {},
	"APPDATA":          {},
	"LOCALAPPDATA":     {},
	"SYSTEMROOT":       {},
	"WINDIR":           {},
	"COMSPEC":          {},
	"PATHEXT":          {},
	"LANG":             {},
	"LC_ALL":           {},
	"LC_CTYPE":         {},
	"SSL_CERT_FILE":    {},
	"SSL_CERT_DIR":     {},
	"PYTHONUTF8":       {},
	"PYTHONIOENCODING": {},
	"XDG_CACHE_HOME":   {},
	"XDG_CONFIG_HOME":  {},
	"HTTP_PROXY":       {},
	"HTTPS_PROXY":      {},
	"NO_PROXY":         {},
	"ALL_PROXY":        {},
}

// filterEnv returns only allowlisted environment entries. Keys are compared
// case-insensitively so lowercase proxy variables are preserved on Unix.
func filterEnv(environ []string) []string {
	filtered := make([]string, 0, len(environ))

	for _, entry := range environ {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, allowed := allowedEnvKeys[strings.ToUpper(key)]; allowed {
			filtered = append(filtered, entry)
		}
	}

	return filtered
}
