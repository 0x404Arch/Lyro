package youtube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	testAPIKey  = "test-api-key"
	testVideoID = "dQw4w9WgXcQ"
)

func newTestProvider(t *testing.T, server *httptest.Server) *MetadataProvider {
	t.Helper()

	provider, err := NewMetadataProvider(testAPIKey, server.Client())
	if err != nil {
		t.Fatalf("NewMetadataProvider() unexpected error: %v", err)
	}
	provider.baseURL = server.URL

	return provider
}

func TestNewMetadataProvider(t *testing.T) {
	t.Parallel()

	t.Run("missing key", func(t *testing.T) {
		t.Parallel()

		provider, err := NewMetadataProvider("", nil)
		if !errors.Is(err, ErrMissingAPIKey) {
			t.Fatalf("NewMetadataProvider() error = %v, want errors.Is(..., ErrMissingAPIKey)", err)
		}
		if provider != nil {
			t.Fatalf("NewMetadataProvider() provider = %+v, want nil", provider)
		}
	})

	t.Run("whitespace key", func(t *testing.T) {
		t.Parallel()

		provider, err := NewMetadataProvider("  \t\n ", nil)
		if !errors.Is(err, ErrMissingAPIKey) {
			t.Fatalf("NewMetadataProvider() error = %v, want errors.Is(..., ErrMissingAPIKey)", err)
		}
		if provider != nil {
			t.Fatalf("NewMetadataProvider() provider = %+v, want nil", provider)
		}
	})

	t.Run("valid key with default client", func(t *testing.T) {
		t.Parallel()

		provider, err := NewMetadataProvider("  "+testAPIKey+"  ", nil)
		if err != nil {
			t.Fatalf("NewMetadataProvider() unexpected error: %v", err)
		}
		if provider.apiKey != testAPIKey {
			t.Fatalf("apiKey = %q, want %q", provider.apiKey, testAPIKey)
		}
		if provider.baseURL != defaultBaseURL {
			t.Fatalf("baseURL = %q, want %q", provider.baseURL, defaultBaseURL)
		}
		if provider.client == nil {
			t.Fatalf("client = nil, want a default client")
		}
		if provider.client.Timeout != 10*time.Second {
			t.Fatalf("client timeout = %v, want 10s", provider.client.Timeout)
		}
	})

	t.Run("custom client preserved", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Timeout: time.Second}
		provider, err := NewMetadataProvider(testAPIKey, client)
		if err != nil {
			t.Fatalf("NewMetadataProvider() unexpected error: %v", err)
		}
		if provider.client != client {
			t.Fatalf("client = %p, want the supplied client %p", provider.client, client)
		}
	})
}

func TestMetadataProviderSongSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/" {
			t.Errorf("path = %q, want %q", r.URL.Path, "/")
		}

		query := r.URL.Query()
		if got := query.Get("part"); got != "snippet,contentDetails" {
			t.Errorf("part = %q, want %q", got, "snippet,contentDetails")
		}
		if got := query.Get("id"); got != testVideoID {
			t.Errorf("id = %q, want %q", got, testVideoID)
		}
		if got := query.Get("key"); got != testAPIKey {
			t.Errorf("key = %q, want %q", got, testAPIKey)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[{"id":"`+testVideoID+`",`+
			`"snippet":{"title":"Never Gonna Give You Up","channelTitle":"Rick Astley"},`+
			`"contentDetails":{"duration":"PT3M33S"}}]}`)
	}))
	defer server.Close()

	provider := newTestProvider(t, server)

	got, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if err != nil {
		t.Fatalf("Song() unexpected error: %v", err)
	}

	want := domain.Song{
		VideoID:  domain.VideoID(testVideoID),
		Title:    "Never Gonna Give You Up",
		Channel:  "Rick Astley",
		Duration: 3*time.Minute + 33*time.Second,
	}
	if got != want {
		t.Fatalf("Song() = %+v, want %+v", got, want)
	}
	if got.Artist != "" || got.Album != "" {
		t.Fatalf("Song() populated Artist/Album = %q/%q, want empty", got.Artist, got.Album)
	}
}

func TestMetadataProviderSongTrimsTextFields(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"items":[{"id":"`+testVideoID+`",`+
			`"snippet":{"title":"  Spaced Title  ","channelTitle":"  Spaced Channel  "},`+
			`"contentDetails":{"duration":"PT45S"}}]}`)
	}))
	defer server.Close()

	provider := newTestProvider(t, server)

	got, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if err != nil {
		t.Fatalf("Song() unexpected error: %v", err)
	}
	if got.Title != "Spaced Title" {
		t.Fatalf("Title = %q, want %q", got.Title, "Spaced Title")
	}
	if got.Channel != "Spaced Channel" {
		t.Fatalf("Channel = %q, want %q", got.Channel, "Spaced Channel")
	}
}

func TestMetadataProviderSongEmptyID(t *testing.T) {
	t.Parallel()

	var called atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called.Store(true)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	provider := newTestProvider(t, server)

	_, err := provider.Song(context.Background(), "")
	if !errors.Is(err, domain.ErrInvalidVideoID) {
		t.Fatalf("Song() error = %v, want errors.Is(..., domain.ErrInvalidVideoID)", err)
	}
	if called.Load() {
		t.Fatalf("Song() performed a network request for an empty video ID")
	}
}

func TestMetadataProviderSongResponseErrors(t *testing.T) {
	t.Parallel()

	validItem := `{"id":"` + testVideoID + `",` +
		`"snippet":{"title":"Title","channelTitle":"Channel"},` +
		`"contentDetails":{"duration":"PT45S"}}`

	tests := []struct {
		name   string
		status int
		body   string
	}{
		{
			name:   "video not found",
			status: http.StatusOK,
			body:   `{"items":[]}`,
		},
		{
			name:   "empty body",
			status: http.StatusOK,
			body:   "",
		},
		{
			name:   "malformed json",
			status: http.StatusOK,
			body:   `{"items":[`,
		},
		{
			name:   "null items",
			status: http.StatusOK,
			body:   `{"items":null}`,
		},
		{
			name:   "multiple items",
			status: http.StatusOK,
			body:   `{"items":[` + validItem + `,` + validItem + `]}`,
		},
		{
			name:   "wrong video id",
			status: http.StatusOK,
			body: `{"items":[{"id":"aaaaaaaaaaa",` +
				`"snippet":{"title":"Title","channelTitle":"Channel"},` +
				`"contentDetails":{"duration":"PT45S"}}]}`,
		},
		{
			name:   "empty video id in response",
			status: http.StatusOK,
			body: `{"items":[{"id":"",` +
				`"snippet":{"title":"Title","channelTitle":"Channel"},` +
				`"contentDetails":{"duration":"PT45S"}}]}`,
		},
		{
			name:   "missing title",
			status: http.StatusOK,
			body: `{"items":[{"id":"` + testVideoID + `",` +
				`"snippet":{"channelTitle":"Channel"},` +
				`"contentDetails":{"duration":"PT45S"}}]}`,
		},
		{
			name:   "blank title",
			status: http.StatusOK,
			body: `{"items":[{"id":"` + testVideoID + `",` +
				`"snippet":{"title":"   ","channelTitle":"Channel"},` +
				`"contentDetails":{"duration":"PT45S"}}]}`,
		},
		{
			name:   "missing duration",
			status: http.StatusOK,
			body: `{"items":[{"id":"` + testVideoID + `",` +
				`"snippet":{"title":"Title","channelTitle":"Channel"}}]}`,
		},
		{
			name:   "invalid duration",
			status: http.StatusOK,
			body: `{"items":[{"id":"` + testVideoID + `",` +
				`"snippet":{"title":"Title","channelTitle":"Channel"},` +
				`"contentDetails":{"duration":"3M33S"}}]}`,
		},
		{
			name:   "response too large",
			status: http.StatusOK,
			body:   strings.Repeat("a", maxResponseBytes+10),
		},
		{
			name:   "internal server error",
			status: http.StatusInternalServerError,
			body:   `{"error":{"message":"boom"}}`,
		},
		{
			name:   "bad gateway",
			status: http.StatusBadGateway,
			body:   "",
		},
		{
			name:   "too many requests",
			status: http.StatusTooManyRequests,
			body:   `{"error":{"message":"slow down"}}`,
		},
		{
			name:   "quota exceeded",
			status: http.StatusForbidden,
			body:   `{"error":{"errors":[{"reason":"quotaExceeded"}]}}`,
		},
		{
			name:   "rate limit exceeded",
			status: http.StatusForbidden,
			body:   `{"error":{"errors":[{"reason":"rateLimitExceeded"}]}}`,
		},
		{
			name:   "forbidden with unrelated reason",
			status: http.StatusForbidden,
			body:   `{"error":{"errors":[{"reason":"forbidden"}]}}`,
		},
		{
			name:   "forbidden with malformed body",
			status: http.StatusForbidden,
			body:   `not json`,
		},
		{
			name:   "unauthorized",
			status: http.StatusUnauthorized,
			body:   `{"error":{"message":"bad key"}}`,
		},
	}

	wantErr := map[string]error{
		"video not found":                 domain.ErrSongNotFound,
		"empty body":                      ErrInvalidResponse,
		"malformed json":                  ErrInvalidResponse,
		"null items":                      domain.ErrSongNotFound,
		"multiple items":                  ErrInvalidResponse,
		"wrong video id":                  ErrInvalidResponse,
		"empty video id in response":      ErrInvalidResponse,
		"missing title":                   ErrInvalidResponse,
		"blank title":                     ErrInvalidResponse,
		"missing duration":                ErrInvalidResponse,
		"invalid duration":                ErrInvalidResponse,
		"response too large":              ErrInvalidResponse,
		"internal server error":           ErrRequestFailed,
		"bad gateway":                     ErrRequestFailed,
		"too many requests":               ErrRateLimited,
		"quota exceeded":                  ErrRateLimited,
		"rate limit exceeded":             ErrRateLimited,
		"forbidden with unrelated reason": ErrUnauthorized,
		"forbidden with malformed body":   ErrUnauthorized,
		"unauthorized":                    ErrUnauthorized,
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			provider := newTestProvider(t, server)

			song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
			if !errors.Is(err, wantErr[tt.name]) {
				t.Fatalf("Song() error = %v, want errors.Is(..., %v)", err, wantErr[tt.name])
			}
			if song != (domain.Song{}) {
				t.Fatalf("Song() = %+v on error, want zero value", song)
			}
			if strings.Contains(err.Error(), testAPIKey) {
				t.Fatalf("error leaks the API key: %q", err)
			}
			if strings.Contains(err.Error(), testVideoID) {
				t.Fatalf("error leaks the request URL video ID: %q", err)
			}
		})
	}
}

func TestMetadataProviderSongContextCancellation(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	provider := newTestProvider(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.Song(ctx, domain.VideoID(testVideoID))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Song() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestMetadataProviderSongTransportError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	provider := newTestProvider(t, server)
	server.Close()

	_, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if !errors.Is(err, ErrRequestFailed) {
		t.Fatalf("Song() error = %v, want errors.Is(..., ErrRequestFailed)", err)
	}
	if strings.Contains(err.Error(), testAPIKey) {
		t.Fatalf("error leaks the API key: %q", err)
	}
	if strings.Contains(err.Error(), testVideoID) {
		t.Fatalf("error leaks the request URL video ID: %q", err)
	}
}

func TestTransportErrorStripsRequestURL(t *testing.T) {
	t.Parallel()

	t.Run("url error", func(t *testing.T) {
		t.Parallel()

		err := transportError(&url.Error{
			Op:  "Get",
			URL: "https://youtube.googleapis.com/youtube/v3/videos?key=" + testAPIKey,
			Err: context.Canceled,
		})

		if !errors.Is(err, ErrRequestFailed) {
			t.Fatalf("transportError() = %v, want errors.Is(..., ErrRequestFailed)", err)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("transportError() = %v, want errors.Is(..., context.Canceled)", err)
		}
		if strings.Contains(err.Error(), testAPIKey) {
			t.Fatalf("transportError() leaks the API key: %q", err)
		}
	})

	t.Run("plain error", func(t *testing.T) {
		t.Parallel()

		inner := errors.New("dial failed")
		err := transportError(inner)

		if !errors.Is(err, ErrRequestFailed) {
			t.Fatalf("transportError() = %v, want errors.Is(..., ErrRequestFailed)", err)
		}
		if !errors.Is(err, inner) {
			t.Fatalf("transportError() = %v, want errors.Is(..., %v)", err, inner)
		}
	})
}

func TestParseISODuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    time.Duration
		wantErr bool
	}{
		{name: "seconds only", input: "PT45S", want: 45 * time.Second},
		{name: "minutes and seconds", input: "PT3M33S", want: 3*time.Minute + 33*time.Second},
		{name: "hours minutes seconds", input: "PT1H2M10S", want: time.Hour + 2*time.Minute + 10*time.Second},
		{name: "days and hours", input: "P1DT2H", want: 26 * time.Hour},
		{name: "days only", input: "P2D", want: 48 * time.Hour},
		{name: "hours only", input: "PT1H", want: time.Hour},
		{name: "zero seconds", input: "PT0S", want: 0},
		{name: "zero days", input: "P0D", want: 0},

		{name: "empty", input: "", wantErr: true},
		{name: "missing P", input: "T1H", wantErr: true},
		{name: "only P", input: "P", wantErr: true},
		{name: "trailing T", input: "PT", wantErr: true},
		{name: "time without T", input: "P1D2H", wantErr: true},
		{name: "day after T", input: "PT1D", wantErr: true},
		{name: "hour before T", input: "P1H", wantErr: true},
		{name: "duplicate hours", input: "PT1H1H", wantErr: true},
		{name: "out of order", input: "PT1S1M", wantErr: true},
		{name: "missing number", input: "PTM", wantErr: true},
		{name: "missing designator", input: "PT1", wantErr: true},
		{name: "fractional seconds", input: "PT1.5S", wantErr: true},
		{name: "weeks", input: "P1W", wantErr: true},
		{name: "years", input: "P1Y", wantErr: true},
		{name: "negative", input: "-P1D", wantErr: true},
		{name: "negative component", input: "P-1D", wantErr: true},
		{name: "lowercase designator", input: "PT1h", wantErr: true},
		{name: "trailing junk", input: "PT1Hx", wantErr: true},
		{name: "duplicate T", input: "PT1HT2H", wantErr: true},
		{name: "seconds overflow", input: "PT9223372037S", wantErr: true},
		{name: "days overflow", input: "P106752D", wantErr: true},
		{name: "accumulated overflow", input: "P106751991167300DT2562047788015215H", wantErr: true},
		{name: "component overflow", input: "P99999999999999999999D", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseISODuration(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseISODuration(%q) = %v, want error", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseISODuration(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("parseISODuration(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
