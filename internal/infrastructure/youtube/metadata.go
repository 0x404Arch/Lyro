// Package youtube implements Lyro's YouTube metadata provider using the
// yt-dlp-go library.
//
// Lyro talks to YouTube's InnerTube player API through
// github.com/0x404Arch/yt-dlp-go. It does not shell out to the yt-dlp
// executable, does not need Python, and does not use the YouTube Data API or a
// Google API key.
package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	ytdlp "github.com/0x404Arch/yt-dlp-go"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	// defaultTimeout bounds one metadata request when the caller supplies a
	// context without an earlier deadline.
	defaultTimeout = 30 * time.Second
)

var (
	// ErrRequestFailed indicates that the metadata request could not be
	// completed, including transport failures and provider-side HTTP errors.
	ErrRequestFailed = errors.New("youtube request failed")

	// ErrInvalidResponse indicates that the provider response could not be
	// trusted as exactly one valid song.
	ErrInvalidResponse = errors.New("invalid youtube metadata")
)

// videoClient is the subset of *ytdlp.Client that the adapter uses. It exists
// so unit tests can exercise the adapter without network access.
type videoClient interface {
	GetVideo(ctx context.Context, idOrURL string) (*ytdlp.Video, error)
}

// MetadataProvider resolves YouTube video IDs into songs.
//
// The provider maps the video id, title, author and duration into
// domain.Song. Song.Artist and Song.Album are left empty because the player
// response identifies the channel author, not necessarily the performing
// artist.
type MetadataProvider struct {
	client  videoClient
	timeout time.Duration
}

var _ application.MetadataProvider = (*MetadataProvider)(nil)

// NewMetadataProvider constructs a provider that talks to YouTube with the
// default HTTP client and timeout. It requires no credential.
func NewMetadataProvider() *MetadataProvider {
	return newMetadataProvider(newClient(defaultTimeout), defaultTimeout)
}

// newClient builds the library client with an explicit HTTP timeout. The
// library's own default is 60 seconds, which is longer than Lyro's budget.
func newClient(timeout time.Duration) *ytdlp.Client {
	return ytdlp.New(ytdlp.WithHTTPClient(&http.Client{Timeout: timeout}))
}

// newMetadataProvider constructs a provider with explicit settings. It is
// unexported so the public API stays minimal while tests can inject a fake
// client and a short timeout.
func newMetadataProvider(client videoClient, timeout time.Duration) *MetadataProvider {
	if client == nil {
		client = newClient(defaultTimeout)
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	return &MetadataProvider{client: client, timeout: timeout}
}

// Song resolves the song metadata for id.
//
// An empty ID fails before any request is made. The caller's context is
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

	// Pass the validated ID rather than the raw user URL. The library accepts
	// either, but the ID is the only value Lyro has already validated.
	video, err := p.client.GetVideo(ctx, id.String())

	// A killed request reports a transport error, not necessarily a context
	// error. Check the context explicitly so cancellation keeps its identity.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return domain.Song{}, fmt.Errorf("youtube song: %w", ctxErr)
	}

	// GetVideo can return a usable metadata-only video together with an error
	// when no client yielded downloadable formats. Phase 1 only needs
	// metadata, so a valid fallback is a success.
	if video != nil {
		return songFromVideo(id, video)
	}

	if err != nil {
		return domain.Song{}, providerError(err)
	}

	return domain.Song{}, fmt.Errorf("youtube song: empty response: %w", ErrInvalidResponse)
}

// songFromVideo maps a player response into a domain song. The response ID must
// match the requested ID, the title must be non-blank and the duration must be
// positive; otherwise the metadata cannot be trusted.
func songFromVideo(id domain.VideoID, video *ytdlp.Video) (domain.Song, error) {
	if video.ID != id.String() {
		return domain.Song{}, fmt.Errorf(
			"youtube song: response id does not match request: %w",
			ErrInvalidResponse,
		)
	}

	title := strings.TrimSpace(video.Title)
	if title == "" {
		return domain.Song{}, fmt.Errorf("youtube song: response title is blank: %w", ErrInvalidResponse)
	}
	if video.Duration <= 0 {
		return domain.Song{}, fmt.Errorf(
			"youtube song: response duration is missing or invalid: %w",
			ErrInvalidResponse,
		)
	}

	return domain.Song{
		VideoID:  id,
		Title:    title,
		Channel:  strings.TrimSpace(video.Author),
		Duration: video.Duration,
	}, nil
}

// providerError classifies a failed library call. HTTP failures are checked
// before playability failures because a joined error can contain both, and a
// rejected request is not conclusive evidence that the video is unavailable.
func providerError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("youtube song: %w", err)
	case errors.Is(err, ytdlp.ErrInvalidVideoID):
		return fmt.Errorf("youtube song: %w", domain.ErrInvalidVideoID)
	}

	var httpErr *ytdlp.HTTPError
	if errors.As(err, &httpErr) {
		return fmt.Errorf("youtube song: %w: %w", ErrRequestFailed, err)
	}

	var playability *ytdlp.PlayabilityError
	if errors.As(err, &playability) {
		return fmt.Errorf("youtube song: %w: %w", domain.ErrVideoUnavailable, err)
	}

	return fmt.Errorf("youtube song: %w: %w", ErrRequestFailed, err)
}
