package youtube

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	ytdlp "github.com/0x404Arch/yt-dlp-go"

	"github.com/0x404Arch/lyro/internal/domain"
)

const testVideoID = domain.VideoID("dQw4w9WgXcQ")

type fakeClient struct {
	calls []string
	video *ytdlp.Video
	err   error
	wait  bool
}

func (f *fakeClient) GetVideo(ctx context.Context, idOrURL string) (*ytdlp.Video, error) {
	f.calls = append(f.calls, idOrURL)
	if f.wait {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	return f.video, f.err
}

func validVideo() *ytdlp.Video {
	return &ytdlp.Video{
		ID:       testVideoID.String(),
		Title:    "  Never Gonna Give You Up  ",
		Author:   "  Rick Astley  ",
		Duration: 3*time.Minute + 33*time.Second,
	}
}

func videoWith(edit func(*ytdlp.Video)) *ytdlp.Video {
	video := validVideo()
	edit(video)

	return video
}

func TestNewMetadataProviderDefaults(t *testing.T) {
	provider := NewMetadataProvider()

	if provider == nil {
		t.Fatal("NewMetadataProvider() = nil, want provider")
	}
	if provider.client == nil {
		t.Fatal("NewMetadataProvider() client = nil, want client")
	}
	if provider.timeout != defaultTimeout {
		t.Fatalf("NewMetadataProvider() timeout = %v, want %v", provider.timeout, defaultTimeout)
	}
}

func TestNewMetadataProviderFallbacks(t *testing.T) {
	client := &fakeClient{}
	provider := newMetadataProvider(client, 0)

	if provider.client != client {
		t.Fatal("newMetadataProvider() did not keep the supplied client")
	}
	if provider.timeout != defaultTimeout {
		t.Fatalf("newMetadataProvider() timeout = %v, want %v", provider.timeout, defaultTimeout)
	}

	provider = newMetadataProvider(nil, -time.Second)
	if provider.client == nil {
		t.Fatal("newMetadataProvider() client = nil, want fallback client")
	}
	if provider.timeout != defaultTimeout {
		t.Fatalf("newMetadataProvider() timeout = %v, want %v", provider.timeout, defaultTimeout)
	}
}

func TestSongSuccess(t *testing.T) {
	client := &fakeClient{video: validVideo()}
	provider := newMetadataProvider(client, time.Second)

	song, err := provider.Song(context.Background(), testVideoID)
	if err != nil {
		t.Fatalf("Song() unexpected error: %v", err)
	}

	if song.VideoID != testVideoID {
		t.Errorf("Song() VideoID = %q, want %q", song.VideoID, testVideoID)
	}
	if song.Title != "Never Gonna Give You Up" {
		t.Errorf("Song() Title = %q, want trimmed title", song.Title)
	}
	if song.Channel != "Rick Astley" {
		t.Errorf("Song() Channel = %q, want trimmed author", song.Channel)
	}
	if song.Artist != "" || song.Album != "" {
		t.Errorf("Song() Artist/Album = %q/%q, want empty", song.Artist, song.Album)
	}
	if song.Duration != 3*time.Minute+33*time.Second {
		t.Errorf("Song() Duration = %v, want 3m33s", song.Duration)
	}

	if len(client.calls) != 1 {
		t.Fatalf("GetVideo() calls = %v, want exactly one", client.calls)
	}
	if client.calls[0] != testVideoID.String() {
		t.Errorf("GetVideo() input = %q, want validated ID %q", client.calls[0], testVideoID)
	}
}

func TestSongAcceptsMetadataWhenFormatsUnavailable(t *testing.T) {
	client := &fakeClient{
		video: validVideo(),
		err: errors.Join(
			ytdlp.ErrNoFormats,
			&ytdlp.PlayabilityError{Client: "TVHTML5", Status: "UNPLAYABLE", Reason: "no stream"},
		),
	}
	provider := newMetadataProvider(client, time.Second)

	song, err := provider.Song(context.Background(), testVideoID)
	if err != nil {
		t.Fatalf("Song() unexpected error for metadata-only fallback: %v", err)
	}
	if song.Title != "Never Gonna Give You Up" {
		t.Errorf("Song() Title = %q, want fallback metadata", song.Title)
	}
}

func TestSongEmptyIDDoesNotCallClient(t *testing.T) {
	client := &fakeClient{video: validVideo()}
	provider := newMetadataProvider(client, time.Second)

	_, err := provider.Song(context.Background(), "")
	if !errors.Is(err, domain.ErrInvalidVideoID) {
		t.Fatalf("Song() error = %v, want domain.ErrInvalidVideoID", err)
	}
	if len(client.calls) != 0 {
		t.Errorf("GetVideo() calls = %v, want none", client.calls)
	}
}

func TestSongRejectsInvalidResponses(t *testing.T) {
	tests := []struct {
		name  string
		video *ytdlp.Video
		err   error
	}{
		{name: "nil response", video: nil, err: nil},
		{name: "id mismatch", video: videoWith(func(v *ytdlp.Video) { v.ID = "aaaaaaaaaaa" })},
		{name: "empty id", video: videoWith(func(v *ytdlp.Video) { v.ID = "" })},
		{name: "blank title", video: videoWith(func(v *ytdlp.Video) { v.Title = "   " })},
		{name: "zero duration", video: videoWith(func(v *ytdlp.Video) { v.Duration = 0 })},
		{name: "negative duration", video: videoWith(func(v *ytdlp.Video) { v.Duration = -time.Second })},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeClient{video: tt.video, err: tt.err}
			provider := newMetadataProvider(client, time.Second)

			_, err := provider.Song(context.Background(), testVideoID)
			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("Song() error = %v, want ErrInvalidResponse", err)
			}
		})
	}
}

func TestSongMapsProviderErrors(t *testing.T) {
	playability := &ytdlp.PlayabilityError{
		Client: "IOS",
		Status: "UNPLAYABLE",
		Reason: "Video unavailable",
	}

	tests := []struct {
		name string
		err  error
		want []error
	}{
		{
			name: "playability",
			err:  playability,
			want: []error{domain.ErrVideoUnavailable},
		},
		{
			name: "http",
			err:  &ytdlp.HTTPError{StatusCode: 429, URL: "https://www.youtube.com/youtubei/v1/player"},
			want: []error{ErrRequestFailed},
		},
		{
			name: "no formats",
			err:  ytdlp.ErrNoFormats,
			want: []error{ErrRequestFailed},
		},
		{
			name: "invalid video id",
			err:  ytdlp.ErrInvalidVideoID,
			want: []error{domain.ErrInvalidVideoID},
		},
		{
			name: "joined playability",
			err:  errors.Join(playability, ytdlp.ErrNoFormats),
			want: []error{domain.ErrVideoUnavailable},
		},
		{
			name: "http wins over playability",
			err: errors.Join(
				playability,
				&ytdlp.HTTPError{StatusCode: 403, URL: "https://www.youtube.com/youtubei/v1/player"},
			),
			want: []error{ErrRequestFailed},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := newMetadataProvider(&fakeClient{err: tt.err}, time.Second)

			_, err := provider.Song(context.Background(), testVideoID)
			for _, want := range tt.want {
				if !errors.Is(err, want) {
					t.Fatalf("Song() error = %v, want %v", err, want)
				}
			}
		})
	}
}

func TestSongPreCanceledContextSkipsClient(t *testing.T) {
	client := &fakeClient{video: validVideo()}
	provider := newMetadataProvider(client, time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.Song(ctx, testVideoID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Song() error = %v, want context.Canceled", err)
	}
	if len(client.calls) != 0 {
		t.Errorf("GetVideo() calls = %v, want none", client.calls)
	}
}

func TestSongPreservesContextCancellation(t *testing.T) {
	client := &fakeClient{err: context.Canceled}
	provider := newMetadataProvider(client, time.Second)

	_, err := provider.Song(context.Background(), testVideoID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Song() error = %v, want context.Canceled", err)
	}
}

func TestSongTimeout(t *testing.T) {
	client := &fakeClient{wait: true}
	provider := newMetadataProvider(client, 20*time.Millisecond)

	start := time.Now()
	_, err := provider.Song(context.Background(), testVideoID)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Song() error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Song() took %v, want it to stop at the provider timeout", elapsed)
	}
	if len(client.calls) != 1 {
		t.Errorf("GetVideo() calls = %v, want exactly one", client.calls)
	}
}

func TestSongErrorsDoNotLeakVideoID(t *testing.T) {
	tests := []struct {
		name  string
		video *ytdlp.Video
		err   error
	}{
		{
			name: "playability",
			err:  &ytdlp.PlayabilityError{Client: "IOS", Status: "UNPLAYABLE", Reason: "Video unavailable"},
		},
		{
			name: "http",
			err:  &ytdlp.HTTPError{StatusCode: 500, URL: "https://www.youtube.com/youtubei/v1/player"},
		},
		{
			name:  "mismatched response id",
			video: videoWith(func(v *ytdlp.Video) { v.ID = "aaaaaaaaaaa" }),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := newMetadataProvider(&fakeClient{video: tt.video, err: tt.err}, time.Second)

			_, err := provider.Song(context.Background(), testVideoID)
			if err == nil {
				t.Fatal("Song() error = nil, want error")
			}
			if strings.Contains(err.Error(), testVideoID.String()) {
				t.Fatalf("Song() error leaks the video ID: %v", err)
			}
		})
	}
}
