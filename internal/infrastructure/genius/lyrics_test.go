package genius

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const testLyricsText = `[Intro]

(Desert you)

[Verse 1]
We're no strangers to love
You know the rules and so do I

[Chorus]
Never gonna give you up`

const testLyricsPage = `<!doctype html>
<html>
<body>
<div id="lyrics-root">
  <div data-lyrics-container="true" class="Lyrics__Container-sc-1">
    <div data-exclude-from-selection="true" class="LyricsHeader__Container-sc-2">
      <h2>Song Name Lyrics</h2>
      <a href="#about">Read More</a>
      <div>You might also like</div>
    </div>
    <a href="/intro"><span>[Intro]</span></a>
    <br/>
    <br/>
    (Desert you)<br/>
    <br/>
    [Verse 1]<br/>
    <a href="/verse"><span>We&#x27;re no strangers to love<br/>You know the rules and so do I</span></a>
    <br/>
    <br/>
  </div>
  <div data-exclude-from-selection="true"><div>Advertisement</div></div>
  <div data-lyrics-container="true" class="Lyrics__Container-sc-1"></div>
  <div data-lyrics-container="true" class="Lyrics__Container-sc-1">
    [Chorus]<br/>
    <i>Never</i> gonna give you up<br/>
    <script>alert('ad')</script>
    <style>.ad{display:none}</style>
  </div>
  <aside><div>You might also like</div></aside>
</div>
</body>
</html>`

func TestNewLyricsProvider(t *testing.T) {
	t.Parallel()

	provider, err := NewLyricsProvider(nil, nil)
	if err == nil {
		t.Fatal("NewLyricsProvider() error = nil, want an error")
	}
	if provider != nil {
		t.Fatalf("NewLyricsProvider() provider = %+v, want nil", provider)
	}

	search, err := NewClient(testToken, nil)
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}

	provider, err = NewLyricsProvider(search, nil)
	if err != nil {
		t.Fatalf("NewLyricsProvider() unexpected error: %v", err)
	}
	if provider.pageClient.Timeout != defaultLyricsTimeout {
		t.Fatalf("default page timeout = %v, want %v", provider.pageClient.Timeout, defaultLyricsTimeout)
	}
	if provider.baseURL != defaultLyricsBaseURL {
		t.Fatalf("baseURL = %q, want %q", provider.baseURL, defaultLyricsBaseURL)
	}

	custom := &http.Client{Timeout: time.Minute}
	provider, err = NewLyricsProvider(search, custom)
	if err != nil {
		t.Fatalf("NewLyricsProvider() unexpected error: %v", err)
	}
	if provider.pageClient != custom {
		t.Fatal("NewLyricsProvider() did not preserve the supplied http.Client")
	}
}

func TestLyricsProviderRetrievesLyrics(t *testing.T) {
	t.Parallel()

	provider := newLyricsTestProvider(t, matchingSearchBody, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("page method = %s, want %s", r.Method, http.MethodGet)
		}
		if r.URL.Path != "/song" {
			t.Errorf("page path = %q, want /song", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("page request carried Authorization %q, want none", got)
		}
		if got := r.Header.Get("User-Agent"); got != lyricsUserAgent {
			t.Errorf("User-Agent = %q, want %q", got, lyricsUserAgent)
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, testLyricsPage)
	})

	lyrics, err := provider.Lyrics(context.Background(), domain.Song{
		Title:  "Song Name",
		Artist: "Artist",
	})
	if err != nil {
		t.Fatalf("Lyrics() unexpected error: %v", err)
	}
	if lyrics.Text != testLyricsText {
		t.Fatalf("Lyrics().Text = %q, want %q", lyrics.Text, testLyricsText)
	}
	if lyrics.Source != lyricsSource {
		t.Fatalf("Lyrics().Source = %q, want %q", lyrics.Source, lyricsSource)
	}
}

func TestLyricsProviderSearchFailure(t *testing.T) {
	t.Parallel()

	provider := newLyricsTestProvider(t, func(*http.Request) string {
		return `{"meta":{"status":200},"response":{"hits":[]}}`
	}, nil)

	_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name"})
	if !errors.Is(err, domain.ErrSongNotFound) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., domain.ErrSongNotFound)", err)
	}
	if !errors.Is(err, ErrNoResults) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., ErrNoResults)", err)
	}
}

func TestLyricsProviderAmbiguousMatch(t *testing.T) {
	t.Parallel()

	const body = `{"meta":{"status":200},"response":{"hits":[
		{"type":"song","index":"song","result":{
			"id":1,"title":"Same Song","artist_names":"Artist One",
			"primary_artist":{"name":"Artist One"},"url":"https://genius.com/one"}},
		{"type":"song","index":"song","result":{
			"id":2,"title":"Same Song","artist_names":"Artist Two",
			"primary_artist":{"name":"Artist Two"},"url":"https://genius.com/two"}}
	]}}`

	provider := newLyricsTestProvider(t, func(*http.Request) string { return body }, nil)

	_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Same Song"})
	if !errors.Is(err, domain.ErrAmbiguousSongMatch) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., domain.ErrAmbiguousSongMatch)", err)
	}
}

func TestLyricsProviderUnavailableLyrics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		page string
	}{
		{
			name: "page without a lyrics container",
			page: `<html><body><div id="lyrics-root"><p>No lyrics here</p></div></body></html>`,
		},
		{
			name: "empty lyrics container",
			page: `<div data-lyrics-container="true"></div>`,
		},
		{
			name: "only line breaks",
			page: `<div data-lyrics-container="true"><br/><br/></div>`,
		},
		{
			name: "only excluded chrome",
			page: `<div data-lyrics-container="true"><div data-exclude-from-selection="true">Header</div></div>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			provider := newLyricsTestProvider(t, matchingSearchBody, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.page)
			})

			_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name", Artist: "Artist"})
			if !errors.Is(err, ErrLyricsUnavailable) {
				t.Fatalf("Lyrics() error = %v, want errors.Is(..., ErrLyricsUnavailable)", err)
			}
			if !errors.Is(err, domain.ErrLyricsNotFound) {
				t.Fatalf("Lyrics() error = %v, want errors.Is(..., domain.ErrLyricsNotFound)", err)
			}
		})
	}
}

func TestLyricsProviderStatusErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		want   error
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, want: ErrLyricsUnauthorized},
		{name: "forbidden", status: http.StatusForbidden, want: ErrLyricsUnauthorized},
		{name: "rate limited", status: http.StatusTooManyRequests, want: ErrLyricsRateLimited},
		{name: "server error", status: http.StatusInternalServerError, want: ErrLyricsRequestFailed},
		{name: "not found", status: http.StatusNotFound, want: ErrLyricsRequestFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			provider := newLyricsTestProvider(t, matchingSearchBody, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			})

			_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name", Artist: "Artist"})
			if !errors.Is(err, tt.want) {
				t.Fatalf("Lyrics() error = %v, want errors.Is(..., %v)", err, tt.want)
			}
			if strings.Contains(err.Error(), testToken) {
				t.Fatalf("Lyrics() error leaks the token: %q", err)
			}
		})
	}
}

func TestLyricsProviderBoundsPage(t *testing.T) {
	t.Parallel()

	provider := newLyricsTestProvider(t, matchingSearchBody, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), maxLyricsPageBytes+1))
	})

	_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name", Artist: "Artist"})
	if !errors.Is(err, ErrLyricsInvalidResponse) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., ErrLyricsInvalidResponse)", err)
	}
}

func TestLyricsProviderPreservesContextCancellation(t *testing.T) {
	t.Parallel()

	provider := newLyricsTestProvider(t, matchingSearchBody, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.Lyrics(ctx, domain.Song{Title: "Song Name", Artist: "Artist"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestLyricsProviderCancelsPageRequest(t *testing.T) {
	t.Parallel()

	pageStarted := make(chan struct{})
	provider := newLyricsTestProvider(t, matchingSearchBody, func(_ http.ResponseWriter, r *http.Request) {
		close(pageStarted)
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		<-pageStarted
		cancel()
	}()

	_, err := provider.Lyrics(ctx, domain.Song{Title: "Song Name", Artist: "Artist"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestLyricsProviderTransportErrorsDoNotLeakURL(t *testing.T) {
	t.Parallel()

	provider := newLyricsTestProvider(t, matchingSearchBody, nil)
	provider.pageClient = &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("network down")
		}),
	}

	_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name", Artist: "Artist"})
	if !errors.Is(err, ErrLyricsRequestFailed) {
		t.Fatalf("Lyrics() error = %v, want errors.Is(..., ErrLyricsRequestFailed)", err)
	}

	message := err.Error()
	for _, forbidden := range []string{testToken, "127.0.0.1", "http://", "/song"} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("Lyrics() error leaks %q: %q", forbidden, message)
		}
	}
}

func TestLyricsProviderRejectsUnexpectedPageURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		url  string
	}{
		{name: "empty", url: ""},
		{name: "relative", url: "/artist-song-lyrics"},
		{name: "insecure scheme", url: "http://genius.com/artist-song-lyrics"},
		{name: "unexpected host", url: "https://evil.example/artist-song-lyrics"},
		{name: "userinfo", url: "https://user:pass@genius.com/artist-song-lyrics"},
		{name: "unsupported scheme", url: "ftp://genius.com/artist-song-lyrics"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var pageHits atomic.Int32
			provider := newLyricsTestProvider(t, func(*http.Request) string {
				return matchingBodyForURL(tt.url)
			}, func(w http.ResponseWriter, _ *http.Request) {
				pageHits.Add(1)
				_, _ = io.WriteString(w, testLyricsPage)
			})
			provider.baseURL = defaultLyricsBaseURL

			_, err := provider.Lyrics(context.Background(), domain.Song{Title: "Song Name", Artist: "Artist"})
			if !errors.Is(err, ErrLyricsInvalidResponse) {
				t.Fatalf("Lyrics() error = %v, want errors.Is(..., ErrLyricsInvalidResponse)", err)
			}
			if pageHits.Load() != 0 {
				t.Fatalf("page handler was called %d times, want 0", pageHits.Load())
			}
		})
	}
}

func TestExtractLyrics(t *testing.T) {
	t.Parallel()

	got, err := extractLyrics([]byte(testLyricsPage))
	if err != nil {
		t.Fatalf("extractLyrics() unexpected error: %v", err)
	}
	if got != testLyricsText {
		t.Fatalf("extractLyrics() = %q, want %q", got, testLyricsText)
	}
}

func TestExtractLyricsTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		page string
		want string
	}{
		{
			name: "no container",
			page: `<html><body><div>No lyrics</div></body></html>`,
			want: "",
		},
		{
			name: "empty document",
			page: "",
			want: "",
		},
		{
			name: "multiple containers",
			page: `<div data-lyrics-container="true">First</div><div data-lyrics-container="true">Second</div>`,
			want: "First\n\nSecond",
		},
		{
			name: "fallback to styling class",
			page: `<div class="Lyrics__Container-sc-1"><div>Line one</div><div>Line two</div></div>`,
			want: "Line one\nLine two",
		},
		{
			name: "nested annotation",
			page: `<div data-lyrics-container="true"><a href="/x"><span>Line one<br/>Line two</span></a></div>`,
			want: "Line one\nLine two",
		},
		{
			name: "block elements",
			page: `<div data-lyrics-container="true"><p>One</p><p>Two</p></div>`,
			want: "One\nTwo",
		},
		{
			name: "consecutive breaks keep blank lines",
			page: `<div data-lyrics-container="true">A<br/><br/>B</div>`,
			want: "A\n\nB",
		},
		{
			name: "entities and non-breaking spaces",
			page: `<div data-lyrics-container="true">We&#x27;re&nbsp;here &amp; now</div>`,
			want: "We're here & now",
		},
		{
			name: "scripts and styles are skipped",
			page: `<div data-lyrics-container="true">Keep<script>drop</script><style>.x{}</style><svg><text>drop</text></svg>This</div>`,
			want: "KeepThis",
		},
		{
			name: "excluded chrome is skipped",
			page: `<div data-lyrics-container="true"><div data-exclude-from-selection="true">Header</div>Lyrics</div>`,
			want: "Lyrics",
		},
		{
			name: "trailing spaces and blank lines are normalized",
			page: `<div data-lyrics-container="true">A   <br/><br/><br/><br/>B<br/></div>`,
			want: "A\n\nB",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := extractLyrics([]byte(tt.page))
			if err != nil {
				t.Fatalf("extractLyrics() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("extractLyrics() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeLyrics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "trim", in: "  A  \n B \n", want: "A\n B"},
		{name: "collapse blank lines", in: "A\n\n\n\nB", want: "A\n\nB"},
		{name: "windows line endings", in: "A\r\nB", want: "A\nB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := normalizeLyrics(tt.in); got != tt.want {
				t.Fatalf("normalizeLyrics(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// newLyricsTestProvider builds a provider whose search client and page client
// both talk to one httptest server. The caller's searchBody builds the JSON
// response from the request, and page handles /song.
func newLyricsTestProvider(
	t *testing.T,
	searchBody func(*http.Request) string,
	page http.HandlerFunc,
) *LyricsProvider {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc(searchPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, searchBody(r))
	})
	if page != nil {
		mux.HandleFunc("/song", page)
	}

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	search, err := NewClient(testToken, server.Client())
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	search.baseURL = server.URL

	provider, err := NewLyricsProvider(search, server.Client())
	if err != nil {
		t.Fatalf("NewLyricsProvider() unexpected error: %v", err)
	}
	provider.baseURL = server.URL

	return provider
}

func matchingSearchBody(r *http.Request) string {
	return matchingBodyForURL("http://" + r.Host + "/song")
}

func matchingBodyForURL(songURL string) string {
	return fmt.Sprintf(`{"meta":{"status":200},"response":{"hits":[
		{"type":"song","index":"song","result":{
			"id":42,"title":"Song Name","title_with_featured":"Song Name",
			"artist_names":"Artist","primary_artist":{"name":"Artist"},
			"featured_artists":[],"album":null,"url":%q,"lyrics_state":"complete"}}
	]}}`, songURL)
}
