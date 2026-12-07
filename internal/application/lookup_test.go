package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	testVideoID = "dQw4w9WgXcQ"
	testURL     = "https://music.youtube.com/watch?v=" + testVideoID
)

type fakeMetadata struct {
	song  domain.Song
	err   error
	calls int
	last  domain.VideoID
	ctx   context.Context
}

func (f *fakeMetadata) Song(ctx context.Context, id domain.VideoID) (domain.Song, error) {
	f.calls++
	f.last = id
	f.ctx = ctx
	if f.err != nil {
		return domain.Song{}, f.err
	}

	return f.song, nil
}

type fakeLyrics struct {
	lyrics domain.Lyrics
	err    error
	calls  int
	last   domain.Song
	ctx    context.Context
}

func (f *fakeLyrics) Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error) {
	f.calls++
	f.last = song
	f.ctx = ctx
	if f.err != nil {
		return domain.Lyrics{}, f.err
	}

	return f.lyrics, nil
}

func newSong() domain.Song {
	return domain.Song{
		VideoID:  domain.VideoID(testVideoID),
		Title:    "Test Title",
		Channel:  "Test Channel",
		Duration: 3*time.Minute + 33*time.Second,
	}
}

func TestLookupServiceLookupSuccess(t *testing.T) {
	t.Parallel()

	song := newSong()
	lyrics := domain.Lyrics{Text: "la la la", Source: "test"}
	metadata := &fakeMetadata{song: song}
	lyricist := &fakeLyrics{lyrics: lyrics}

	service, err := NewLookupService(metadata, lyricist)
	if err != nil {
		t.Fatalf("NewLookupService() unexpected error: %v", err)
	}

	result, err := service.Lookup(context.Background(), testURL)
	if err != nil {
		t.Fatalf("Lookup() unexpected error: %v", err)
	}

	if result.Song != song {
		t.Fatalf("Lookup().Song = %+v, want %+v", result.Song, song)
	}
	if result.Lyrics != lyrics {
		t.Fatalf("Lookup().Lyrics = %+v, want %+v", result.Lyrics, lyrics)
	}
	if metadata.calls != 1 {
		t.Fatalf("metadata calls = %d, want 1", metadata.calls)
	}
	if metadata.last != domain.VideoID(testVideoID) {
		t.Fatalf("metadata received id %q, want %q", metadata.last, testVideoID)
	}
	if lyricist.calls != 1 {
		t.Fatalf("lyrics calls = %d, want 1", lyricist.calls)
	}
	if lyricist.last != song {
		t.Fatalf("lyrics received song %+v, want %+v", lyricist.last, song)
	}
}

func TestNewLookupServiceRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	valid := &fakeMetadata{}

	tests := []struct {
		name     string
		metadata MetadataProvider
		lyrics   LyricsProvider
	}{
		{
			name:     "nil metadata",
			metadata: nil,
			lyrics:   &fakeLyrics{},
		},
		{
			name:     "nil lyrics",
			metadata: valid,
			lyrics:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service, err := NewLookupService(tt.metadata, tt.lyrics)
			if err == nil {
				t.Fatalf("NewLookupService() error = nil, want error")
			}
			if service != nil {
				t.Fatalf("NewLookupService() service = %+v, want nil", service)
			}
		})
	}
}

func TestLookupServiceLookupInvalidURLSkipsProviders(t *testing.T) {
	t.Parallel()

	metadata := &fakeMetadata{song: newSong()}
	lyricist := &fakeLyrics{lyrics: domain.Lyrics{Text: "la"}}

	service, err := NewLookupService(metadata, lyricist)
	if err != nil {
		t.Fatalf("NewLookupService() unexpected error: %v", err)
	}

	_, err = service.Lookup(context.Background(), "https://example.com/watch?v="+testVideoID)
	if !errors.Is(err, domain.ErrUnsupportedHost) {
		t.Fatalf("Lookup() error = %v, want errors.Is(..., domain.ErrUnsupportedHost)", err)
	}
	if metadata.calls != 0 {
		t.Fatalf("metadata calls = %d, want 0", metadata.calls)
	}
	if lyricist.calls != 0 {
		t.Fatalf("lyrics calls = %d, want 0", lyricist.calls)
	}
}

func TestLookupServiceLookupFailures(t *testing.T) {
	t.Parallel()

	metadataErr := errors.New("metadata boom")
	lyricsErr := errors.New("lyrics boom")

	tests := []struct {
		name       string
		song       domain.Song
		metadata   error
		lyrics     domain.Lyrics
		lyricsErr  error
		wantErr    error
		wantLyrics int
	}{
		{
			name:       "metadata failure short-circuits lyrics",
			metadata:   metadataErr,
			wantErr:    metadataErr,
			wantLyrics: 0,
		},
		{
			name:       "lyrics failure",
			lyricsErr:  lyricsErr,
			wantErr:    lyricsErr,
			wantLyrics: 1,
		},
		{
			name:       "blank lyrics",
			lyrics:     domain.Lyrics{Text: ""},
			wantErr:    domain.ErrLyricsNotFound,
			wantLyrics: 1,
		},
		{
			name:       "whitespace-only lyrics",
			lyrics:     domain.Lyrics{Text: "  \n\t "},
			wantErr:    domain.ErrLyricsNotFound,
			wantLyrics: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			metadata := &fakeMetadata{song: tt.song, err: tt.metadata}
			lyricist := &fakeLyrics{lyrics: tt.lyrics, err: tt.lyricsErr}

			service, err := NewLookupService(metadata, lyricist)
			if err != nil {
				t.Fatalf("NewLookupService() unexpected error: %v", err)
			}

			result, err := service.Lookup(context.Background(), testURL)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Lookup() error = %v, want errors.Is(..., %v)", err, tt.wantErr)
			}
			if result != (LookupResult{}) {
				t.Fatalf("Lookup() result = %+v on error, want zero value", result)
			}
			if lyricist.calls != tt.wantLyrics {
				t.Fatalf("lyrics calls = %d, want %d", lyricist.calls, tt.wantLyrics)
			}
		})
	}
}

func TestLookupServicePropagatesContext(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}

	metadata := &fakeMetadata{song: newSong()}
	lyricist := &fakeLyrics{lyrics: domain.Lyrics{Text: "la"}}

	service, err := NewLookupService(metadata, lyricist)
	if err != nil {
		t.Fatalf("NewLookupService() unexpected error: %v", err)
	}

	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	if _, err := service.Lookup(ctx, testURL); err != nil {
		t.Fatalf("Lookup() unexpected error: %v", err)
	}

	if metadata.ctx != ctx {
		t.Fatalf("metadata received a different context")
	}
	if lyricist.ctx != ctx {
		t.Fatalf("lyrics received a different context")
	}
	if got := metadata.ctx.Value(ctxKey{}); got != "marker" {
		t.Fatalf("metadata context value = %v, want marker", got)
	}
}

func TestLookupServicePreservesContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	metadata := &fakeMetadata{err: ctx.Err()}
	lyricist := &fakeLyrics{}

	service, err := NewLookupService(metadata, lyricist)
	if err != nil {
		t.Fatalf("NewLookupService() unexpected error: %v", err)
	}

	_, err = service.Lookup(ctx, testURL)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Lookup() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestLookupServiceErrorsDoNotLeakURL(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-token"

	service, err := NewLookupService(
		&fakeMetadata{err: errors.New("metadata down")},
		&fakeLyrics{},
	)
	if err != nil {
		t.Fatalf("NewLookupService() unexpected error: %v", err)
	}

	rawURL := "https://youtube.com/watch?v=" + testVideoID + "&token=" + secret

	_, err = service.Lookup(context.Background(), rawURL)
	if err == nil {
		t.Fatalf("Lookup() error = nil, want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks the raw URL token: %q", err)
	}
}
