package genius

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const testToken = "super-secret-genius-token"

func TestNewClient(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"", "   ", "\n\t"} {
		token := token
		t.Run("blank token", func(t *testing.T) {
			t.Parallel()

			client, err := NewClient(token, nil)
			if !errors.Is(err, ErrMissingToken) {
				t.Fatalf("NewClient() error = %v, want errors.Is(..., ErrMissingToken)", err)
			}
			if client != nil {
				t.Fatalf("NewClient() client = %+v, want nil", client)
			}
		})
	}

	client, err := NewClient("  token  ", nil)
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	if client.token != "token" {
		t.Fatalf("client.token = %q, want %q", client.token, "token")
	}
	if client.client.Timeout != defaultTimeout {
		t.Fatalf("default timeout = %v, want %v", client.client.Timeout, defaultTimeout)
	}
	if client.baseURL != defaultBaseURL {
		t.Fatalf("baseURL = %q, want %q", client.baseURL, defaultBaseURL)
	}

	custom := &http.Client{Timeout: time.Minute}
	client, err = NewClient("token", custom)
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	if client.client != custom {
		t.Fatalf("client did not preserve the supplied http.Client")
	}
}

func TestSearchRequestAndMapping(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want %s", r.Method, http.MethodGet)
		}
		if r.URL.Path != searchPath {
			t.Errorf("path = %q, want %q", r.URL.Path, searchPath)
		}
		if got := r.URL.Query().Get("q"); got != "Song Name Artist" {
			t.Errorf("q = %q, want %q", got, "Song Name Artist")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q, want %q", got, "Bearer "+testToken)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		if strings.Contains(r.URL.RawQuery, testToken) {
			t.Errorf("request URL contains the token")
		}

		writeJSON(w, `{
			"meta": {"status": 200},
			"response": {"hits": [
				{"type": "artist", "index": "artist", "result": null},
				{"type": "song", "index": "song", "result": {
					"id": 42,
					"title": "Song Name",
					"title_with_featured": "Song Name (feat. Other)",
					"artist_names": "Artist feat. Other",
					"primary_artist": {"name": "Artist"},
					"featured_artists": [{"name": "Other"}],
					"album": {"name": "Album"},
					"url": "https://genius.com/artist-song-name-lyrics",
					"lyrics_state": "complete"
				}}
			]}
		}`)
	})

	song := domain.Song{
		Title:   "Song Name (Official Video)",
		Artist:  "Artist",
		Channel: "Artist - Topic",
	}

	candidates, err := client.Search(context.Background(), song)
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Search() returned %d candidates, want 1", len(candidates))
	}

	want := Candidate{
		ID:                42,
		Title:             "Song Name",
		TitleWithFeatured: "Song Name (feat. Other)",
		Artist:            "Artist",
		FeaturedArtists:   []string{"Other"},
		Album:             "Album",
		URL:               "https://genius.com/artist-song-name-lyrics",
		LyricsState:       "complete",
	}
	got := candidates[0]
	if got.ID != want.ID || got.Title != want.Title || got.TitleWithFeatured != want.TitleWithFeatured ||
		got.Artist != want.Artist || got.Album != want.Album || got.URL != want.URL ||
		got.LyricsState != want.LyricsState {
		t.Fatalf("Search() candidate = %+v, want %+v", got, want)
	}
	if len(got.FeaturedArtists) != 1 || got.FeaturedArtists[0] != "Other" {
		t.Fatalf("Search() featured artists = %v, want [Other]", got.FeaturedArtists)
	}
}

func TestSearchQueryIgnoresChannelAndSupportsUnicode(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "Été Artiste" {
			t.Errorf("q = %q, want %q", got, "Été Artiste")
		}
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[]}}`)
	})

	_, err := client.Search(context.Background(), domain.Song{
		Title:   "Été (Official Video)",
		Artist:  "Artiste",
		Channel: "Some Channel",
	})
	if !errors.Is(err, ErrNoResults) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrNoResults)", err)
	}
}

func TestSearchEmptyAndNonSongHits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{
			name: "empty hits",
			body: `{"meta":{"status":200},"response":{"hits":[]}}`,
		},
		{
			name: "non-song hits only",
			body: `{"meta":{"status":200},"response":{"hits":[
				{"type":"artist","index":"artist","result":{"id":1,"title":"Artist"}}
			]}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, tt.body)
			})

			_, err := client.Search(context.Background(), domain.Song{Title: "Song"})
			if !errors.Is(err, ErrNoResults) {
				t.Fatalf("Search() error = %v, want errors.Is(..., ErrNoResults)", err)
			}
			if !errors.Is(err, domain.ErrSongNotFound) {
				t.Fatalf("Search() error = %v, want errors.Is(..., domain.ErrSongNotFound)", err)
			}
		})
	}
}

func TestSearchReturnsMixedSongHits(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[
			{"type":"artist","index":"artist","result":null},
			{"type":"song","index":"song","result":{"id":1,"title":"First"}},
			{"type":"song","index":"song","result":{"id":2,"title":"Second"}}
		]}}`)
	})

	candidates, err := client.Search(context.Background(), domain.Song{Title: "Song"})
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("Search() returned %d candidates, want 2", len(candidates))
	}
}

func TestSearchMapsPrimaryArtistFallback(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":{
				"id":1,
				"title":"Song",
				"artist_names":"Fallback Artist",
				"primary_artist":{"name":""},
				"featured_artists":[{"name":""},{"name":"Featured"}],
				"album":null
			}}
		]}}`)
	})

	candidates, err := client.Search(context.Background(), domain.Song{Title: "Song"})
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Search() returned %d candidates, want 1", len(candidates))
	}
	if candidates[0].Artist != "Fallback Artist" {
		t.Fatalf("Artist = %q, want %q", candidates[0].Artist, "Fallback Artist")
	}
	if len(candidates[0].FeaturedArtists) != 1 || candidates[0].FeaturedArtists[0] != "Featured" {
		t.Fatalf("FeaturedArtists = %v, want [Featured]", candidates[0].FeaturedArtists)
	}
	if candidates[0].Album != "" {
		t.Fatalf("Album = %q, want empty", candidates[0].Album)
	}
}

func TestSearchHTTPStatusErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		want   error
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, want: ErrUnauthorized},
		{name: "forbidden", status: http.StatusForbidden, want: ErrUnauthorized},
		{name: "rate limited", status: http.StatusTooManyRequests, want: ErrRateLimited},
		{name: "bad request", status: http.StatusBadRequest, want: ErrRequestFailed},
		{name: "server error", status: http.StatusInternalServerError, want: ErrRequestFailed},
		{name: "unavailable", status: http.StatusServiceUnavailable, want: ErrRequestFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"meta":{"status":` + fmt.Sprint(tt.status) + `}}`))
			})

			_, err := client.Search(context.Background(), domain.Song{Title: "Song"})
			if !errors.Is(err, tt.want) {
				t.Fatalf("Search() error = %v, want errors.Is(..., %v)", err, tt.want)
			}
		})
	}
}

func TestSearchMetaStatusErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		want   error
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, want: ErrUnauthorized},
		{name: "forbidden", status: http.StatusForbidden, want: ErrUnauthorized},
		{name: "rate limited", status: http.StatusTooManyRequests, want: ErrRateLimited},
		{name: "server error", status: http.StatusInternalServerError, want: ErrRequestFailed},
		{name: "unprocessable", status: http.StatusUnprocessableEntity, want: ErrInvalidResponse},
		{name: "missing status", status: 0, want: ErrInvalidResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, `{"meta":{"status":`+fmt.Sprint(tt.status)+`},"response":{"hits":[]}}`)
			})

			_, err := client.Search(context.Background(), domain.Song{Title: "Song"})
			if !errors.Is(err, tt.want) {
				t.Fatalf("Search() error = %v, want errors.Is(..., %v)", err, tt.want)
			}
		})
	}
}

func TestSearchInvalidResponses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{`},
		{name: "missing response", body: `{"meta":{"status":200}}`},
		{name: "missing hits", body: `{"meta":{"status":200},"response":{}}`},
		{name: "song hit without result", body: `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":null}
		]}}`},
		{name: "blank title", body: `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":{"id":1,"title":"   "}}
		]}}`},
		{name: "invalid id", body: `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":{"id":0,"title":"Song"}}
		]}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, tt.body)
			})

			_, err := client.Search(context.Background(), domain.Song{Title: "Song"})
			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("Search() error = %v, want errors.Is(..., ErrInvalidResponse)", err)
			}
		})
	}
}

func TestSearchRejectsOversizedResponse(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxResponseBytes+1))
	})

	_, err := client.Search(context.Background(), domain.Song{Title: "Song"})
	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrInvalidResponse)", err)
	}
}

func TestSearchBlankTitleMakesNoRequest(t *testing.T) {
	t.Parallel()

	called := false
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		called = true
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[]}}`)
	})

	_, err := client.Search(context.Background(), domain.Song{Title: "   ", Artist: "Artist"})
	if !errors.Is(err, ErrEmptyQuery) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrEmptyQuery)", err)
	}
	if called {
		t.Fatalf("Search() made a request for a blank title")
	}
}

func TestSearchPreservesContextCancellation(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[]}}`)
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.Search(ctx, domain.Song{Title: "Song"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Search() error = %v, want errors.Is(..., context.Canceled)", err)
	}
}

func TestSearchTransportFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL := server.URL
	server.Close()

	client, err := NewClient(testToken, server.Client())
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	client.baseURL = baseURL

	_, err = client.Search(context.Background(), domain.Song{Title: "Song"})
	if !errors.Is(err, ErrRequestFailed) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrRequestFailed)", err)
	}
}

func TestSearchTransportErrorsDoNotLeakSecrets(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL := server.URL
	server.Close()

	client, err := NewClient(testToken, server.Client())
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	client.baseURL = baseURL

	const searchTerm = "Secret Search Term"
	_, err = client.Search(context.Background(), domain.Song{Title: searchTerm})
	if !errors.Is(err, ErrRequestFailed) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrRequestFailed)", err)
	}

	message := err.Error()
	for _, forbidden := range []string{testToken, searchTerm, "Secret", baseURL} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("error leaks %q: %q", forbidden, message)
		}
	}
}

func TestSearchErrorsDoNotLeakSecrets(t *testing.T) {
	t.Parallel()

	const searchTerm = "Secret Search Term"
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"meta":{"status":401,"message":"invalid token"}}`))
	})

	_, err := client.Search(context.Background(), domain.Song{Title: searchTerm})
	if err == nil {
		t.Fatalf("Search() error = nil, want error")
	}

	message := err.Error()
	for _, forbidden := range []string{testToken, searchTerm, "Secret", "api.genius.com", "invalid token"} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("error leaks %q: %q", forbidden, message)
		}
	}
}

func TestSearchRetriesWithALooserQuery(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	queries := make(chan string, 4)

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		queries <- r.URL.Query().Get("q")

		if requests.Load() == 1 {
			writeJSON(w, `{"meta":{"status":200},"response":{"hits":[]}}`)
			return
		}

		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":{"id":1,"title":"Song Name","primary_artist":{"name":"Artist"}}}
		]}}`)
	})

	candidates, err := client.Search(
		context.Background(),
		domain.Song{Title: "Song Name (From the Motion Picture)"},
	)
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Search() returned %d candidates, want 1", len(candidates))
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("Search() made %d requests, want 2", got)
	}

	close(queries)
	var sent []string
	for q := range queries {
		sent = append(sent, q)
	}
	if len(sent) != 2 || sent[0] != "Song Name (From the Motion Picture)" || sent[1] != "Song Name" {
		t.Fatalf("Search() queries = %q, want the primary query then the looser one", sent)
	}
}

func TestSearchDoesNotRetryWhenHitsExist(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeJSON(w, `{"meta":{"status":200},"response":{"hits":[
			{"type":"song","index":"song","result":{"id":1,"title":"Song Name"}}
		]}}`)
	})

	if _, err := client.Search(context.Background(), domain.Song{Title: "Song Name (From the Motion Picture)"}); err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("Search() made %d requests, want 1", got)
	}
}

func TestSearchDoesNotRetryProviderFailures(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"meta":{"status":401}}`))
	})

	_, err := client.Search(context.Background(), domain.Song{Title: "Song Name (From the Motion Picture)"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Search() error = %v, want errors.Is(..., ErrUnauthorized)", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("Search() made %d requests, want 1", got)
	}
}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := NewClient(testToken, server.Client())
	if err != nil {
		t.Fatalf("NewClient() unexpected error: %v", err)
	}
	client.baseURL = server.URL

	return client
}

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}
