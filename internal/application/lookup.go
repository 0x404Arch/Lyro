// Package application implements Lyro's use cases and declares the ports that
// infrastructure adapters satisfy.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/0x404Arch/lyro/internal/domain"
)

// MetadataProvider resolves a video identifier into a normalized song.
type MetadataProvider interface {
	// Song returns the song metadata for id. Implementations should return an
	// error wrapping domain.ErrSongNotFound when they can conclusively
	// determine that the video does not exist or is unavailable. When the
	// provider cannot distinguish that case from another failure, it returns a
	// provider-specific error instead.
	Song(ctx context.Context, id domain.VideoID) (domain.Song, error)
}

// LyricsProvider retrieves lyrics for a song.
//
// The single method deliberately encapsulates provider-specific song search,
// result matching and retrieval so that provider-specific identifiers, such as
// a Genius song ID, never leak into the application layer. The trade-off is a
// coarse port: callers cannot observe or steer the individual search and fetch
// steps, and the adapter owns all matching heuristics.
type LyricsProvider interface {
	// Lyrics returns the lyrics for song. Implementations must return an error
	// wrapping domain.ErrLyricsNotFound when no lyrics are available.
	Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error)
}

// LookupResult is a resolved song together with its lyrics.
type LookupResult struct {
	// Song is the resolved song metadata.
	Song domain.Song
	// Lyrics is the retrieved lyrics.
	Lyrics domain.Lyrics
}

// LookupService resolves a YouTube URL into a song and its lyrics.
type LookupService struct {
	metadata MetadataProvider
	lyrics   LyricsProvider
}

// NewLookupService constructs a LookupService from its dependencies. It
// returns an error when either dependency is nil.
func NewLookupService(metadata MetadataProvider, lyrics LyricsProvider) (*LookupService, error) {
	if metadata == nil {
		return nil, errors.New("new lookup service: metadata provider is required")
	}
	if lyrics == nil {
		return nil, errors.New("new lookup service: lyrics provider is required")
	}

	return &LookupService{metadata: metadata, lyrics: lyrics}, nil
}

// Lookup validates rawURL, resolves the song metadata and retrieves the song's
// lyrics.
//
// The URL is validated before any provider is called. Provider failures are
// wrapped with lowercase context and preserve their cause, so callers can
// branch with errors.Is. Errors never include the raw URL.
func (s *LookupService) Lookup(ctx context.Context, rawURL string) (LookupResult, error) {
	id, err := domain.ParseVideoURL(rawURL)
	if err != nil {
		return LookupResult{}, fmt.Errorf("lookup song: %w", err)
	}

	song, err := s.metadata.Song(ctx, id)
	if err != nil {
		return LookupResult{}, fmt.Errorf("lookup song: resolve metadata: %w", err)
	}

	lyrics, err := s.lyrics.Lyrics(ctx, song)
	if err != nil {
		return LookupResult{}, fmt.Errorf("lookup song: retrieve lyrics: %w", err)
	}

	if strings.TrimSpace(lyrics.Text) == "" {
		return LookupResult{}, fmt.Errorf("lookup song: retrieve lyrics: empty lyrics: %w", domain.ErrLyricsNotFound)
	}

	return LookupResult{Song: song, Lyrics: lyrics}, nil
}
