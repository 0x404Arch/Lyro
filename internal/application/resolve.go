package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/0x404Arch/lyro/internal/domain"
)

// ResolveService resolves a YouTube URL into song metadata.
type ResolveService struct {
	metadata MetadataProvider
}

// NewResolveService constructs a ResolveService from its metadata provider. It
// returns an error when metadata is nil.
func NewResolveService(metadata MetadataProvider) (*ResolveService, error) {
	if metadata == nil {
		return nil, errors.New("new resolve service: metadata provider is required")
	}

	return &ResolveService{metadata: metadata}, nil
}

// Resolve validates rawURL and returns the metadata of the song it identifies.
//
// The URL is validated before the provider is called. Failures are wrapped with
// lowercase context and preserve their cause, so callers can branch with
// errors.Is. Errors never include the raw URL, and the provider receives ctx
// unchanged.
func (s *ResolveService) Resolve(ctx context.Context, rawURL string) (domain.Song, error) {
	song, err := resolveMetadata(ctx, s.metadata, rawURL)
	if err != nil {
		return domain.Song{}, fmt.Errorf("resolve song: %w", err)
	}

	return song, nil
}

// resolveMetadata parses rawURL and resolves its song metadata with provider.
//
// Parsing happens first, so an invalid URL never reaches the provider. Parse
// errors are returned unwrapped so each use case can add its own context, while
// provider errors carry a stage prefix. Every error preserves its cause for
// errors.Is and never includes the raw URL.
func resolveMetadata(ctx context.Context, provider MetadataProvider, rawURL string) (domain.Song, error) {
	id, err := domain.ParseVideoURL(rawURL)
	if err != nil {
		return domain.Song{}, err
	}

	song, err := provider.Song(ctx, id)
	if err != nil {
		return domain.Song{}, fmt.Errorf("resolve metadata: %w", err)
	}

	return song, nil
}
