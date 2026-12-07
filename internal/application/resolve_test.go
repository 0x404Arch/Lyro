package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/0x404Arch/lyro/internal/domain"
)

func TestResolveServiceResolveSuccess(t *testing.T) {
	t.Parallel()

	song := newSong()
	metadata := &fakeMetadata{song: song}

	service, err := NewResolveService(metadata)
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	got, err := service.Resolve(context.Background(), testURL)
	if err != nil {
		t.Fatalf("Resolve() unexpected error: %v", err)
	}

	if got != song {
		t.Fatalf("Resolve() = %+v, want %+v", got, song)
	}
	if metadata.calls != 1 {
		t.Fatalf("metadata calls = %d, want 1", metadata.calls)
	}
	if metadata.last != domain.VideoID(testVideoID) {
		t.Fatalf("metadata received id %q, want %q", metadata.last, testVideoID)
	}
}

func TestNewResolveServiceRejectsNilMetadata(t *testing.T) {
	t.Parallel()

	service, err := NewResolveService(nil)
	if err == nil {
		t.Fatalf("NewResolveService() error = nil, want error")
	}
	if service != nil {
		t.Fatalf("NewResolveService() service = %+v, want nil", service)
	}
	if !strings.Contains(err.Error(), "metadata provider is required") {
		t.Fatalf("NewResolveService() error = %q, want it to mention the metadata provider", err)
	}
}

func TestResolveServiceInvalidURLSkipsProvider(t *testing.T) {
	t.Parallel()

	metadata := &fakeMetadata{song: newSong()}

	service, err := NewResolveService(metadata)
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	song, err := service.Resolve(context.Background(), "https://example.com/watch?v="+testVideoID)
	if !errors.Is(err, domain.ErrUnsupportedHost) {
		t.Fatalf("Resolve() error = %v, want errors.Is(..., domain.ErrUnsupportedHost)", err)
	}
	if song != (domain.Song{}) {
		t.Fatalf("Resolve() song = %+v on error, want zero value", song)
	}
	if metadata.calls != 0 {
		t.Fatalf("metadata calls = %d, want 0", metadata.calls)
	}
}

func TestResolveServiceProviderFailure(t *testing.T) {
	t.Parallel()

	providerErr := errors.New("metadata boom")

	service, err := NewResolveService(&fakeMetadata{err: providerErr})
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	song, err := service.Resolve(context.Background(), testURL)
	if !errors.Is(err, providerErr) {
		t.Fatalf("Resolve() error = %v, want errors.Is(..., provider error)", err)
	}
	if song != (domain.Song{}) {
		t.Fatalf("Resolve() song = %+v on error, want zero value", song)
	}
	if !strings.Contains(err.Error(), "resolve song") {
		t.Fatalf("Resolve() error = %q, want it to mention resolve song", err)
	}
}

func TestResolveServicePropagatesContext(t *testing.T) {
	t.Parallel()

	type ctxKey struct{}

	metadata := &fakeMetadata{song: newSong()}

	service, err := NewResolveService(metadata)
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	if _, err := service.Resolve(ctx, testURL); err != nil {
		t.Fatalf("Resolve() unexpected error: %v", err)
	}

	if metadata.ctx != ctx {
		t.Fatalf("metadata received a different context")
	}
	if got := metadata.ctx.Value(ctxKey{}); got != "marker" {
		t.Fatalf("metadata context value = %v, want marker", got)
	}
}

func TestResolveServicePreservesContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	service, err := NewResolveService(&fakeMetadata{err: ctx.Err()})
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	_, err = service.Resolve(ctx, testURL)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Resolve() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestResolveServiceErrorsDoNotLeakURL(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-token"

	service, err := NewResolveService(&fakeMetadata{err: errors.New("metadata down")})
	if err != nil {
		t.Fatalf("NewResolveService() unexpected error: %v", err)
	}

	rawURL := "https://youtube.com/watch?v=" + testVideoID + "&token=" + secret

	_, err = service.Resolve(context.Background(), rawURL)
	if err == nil {
		t.Fatalf("Resolve() error = nil, want error")
	}
	for _, forbidden := range []string{secret, rawURL, testVideoID} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("error leaks %q: %q", forbidden, err)
		}
	}
}
