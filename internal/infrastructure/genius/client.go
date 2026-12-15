// Package genius implements Lyro's Genius song search and matching adapter.
//
// The package deliberately covers discovery only. The Genius API does not
// return full lyrics, and this milestone does not attempt to retrieve or scrape
// them. Search results are matched by a pure function so the heuristics can be
// tested without network access.
package genius

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	// defaultBaseURL is the Genius API origin, without the search path.
	defaultBaseURL = "https://api.genius.com"

	// searchPath is the Genius song search resource.
	searchPath = "/search"

	// defaultTimeout bounds a single search request when the caller does not
	// supply an HTTP client.
	defaultTimeout = 10 * time.Second

	// maxResponseBytes bounds how many response body bytes are read.
	maxResponseBytes = 1 << 20 // 1 MiB
)

var (
	// ErrMissingToken indicates that the client was constructed without a
	// Genius access token.
	ErrMissingToken = errors.New("missing genius token")

	// ErrRequestFailed indicates that the request could not be completed,
	// including transport failures and provider-side server errors.
	ErrRequestFailed = errors.New("genius request failed")

	// ErrRateLimited indicates that Genius rejected the request because of
	// rate limiting.
	ErrRateLimited = errors.New("genius rate limited")

	// ErrUnauthorized indicates that the access token was rejected.
	ErrUnauthorized = errors.New("genius unauthorized")

	// ErrInvalidResponse indicates that the response could not be interpreted
	// as a valid search result.
	ErrInvalidResponse = errors.New("invalid genius response")
)

// Client calls the Genius search API. It is safe for concurrent use when its
// underlying http.Client is safe for concurrent use.
type Client struct {
	token   string
	client  *http.Client
	baseURL string
}

// NewClient constructs a Genius client. The access token is trimmed and must
// not be blank. A nil client is replaced by an http.Client with a 10-second
// timeout.
func NewClient(accessToken string, httpClient *http.Client) (*Client, error) {
	token := strings.TrimSpace(accessToken)
	if token == "" {
		return nil, fmt.Errorf("new genius client: %w", ErrMissingToken)
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}

	return &Client{
		token:   token,
		client:  httpClient,
		baseURL: defaultBaseURL,
	}, nil
}

// Search builds a query from song, calls Genius's search endpoint, filters
// non-song hits, and maps usable hits to candidates. It performs no matching;
// callers use Match on the returned candidates.
//
// Genius matches search phrases literally, so a title laden with packaging such
// as "Song (Official Video) [4K Remaster]" can return nothing. Search therefore
// retries once with a looser query when the first request yields no usable song
// hits. At most two requests are made, and errors other than "no results" are
// never retried.
//
// Search returns an error wrapping domain.ErrSongNotFound when Genius returns
// no usable song hits. Errors never include the access token or request URL.
func (c *Client) Search(ctx context.Context, song domain.Song) ([]Candidate, error) {
	primary, err := buildQuery(song)
	if err != nil {
		return nil, fmt.Errorf("genius search: %w", err)
	}

	candidates, err := c.search(ctx, primary)
	if err == nil {
		return candidates, nil
	}
	if !errors.Is(err, ErrNoResults) {
		return nil, err
	}

	fallback, ok := buildFallbackQuery(song, primary)
	if !ok {
		return nil, err
	}

	return c.search(ctx, fallback)
}

// search performs one query and maps the results. It returns an error wrapping
// ErrNoResults when the response contains no usable song hits.
func (c *Client) search(ctx context.Context, query query) ([]Candidate, error) {
	body, err := c.fetch(ctx, query.string())
	if err != nil {
		return nil, err
	}

	candidates, err := decodeCandidates(body)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("genius search: %w: %w", ErrNoResults, domain.ErrSongNotFound)
	}

	return candidates, nil
}

// fetch performs the search request and returns a bounded response body.
func (c *Client) fetch(ctx context.Context, query string) ([]byte, error) {
	endpoint, err := url.Parse(strings.TrimSuffix(c.baseURL, "/") + searchPath)
	if err != nil {
		return nil, fmt.Errorf("genius search: build request: %w", ErrRequestFailed)
	}

	values := endpoint.Query()
	values.Set("q", query)
	endpoint.RawQuery = values.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("genius search: build request: %w", ErrRequestFailed)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, transportError(err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return nil, statusError(resp.StatusCode)
	}

	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, err
	}

	return body, nil
}

// readResponseBody bounds and reads a response body.
func readResponseBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("genius search: read response: %w", ErrRequestFailed)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf(
			"genius search: response exceeds %d bytes: %w",
			maxResponseBytes, ErrInvalidResponse,
		)
	}

	return data, nil
}

// transportError wraps a transport failure while dropping the request URL,
// which carries the search terms, from the reported message.
func transportError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return fmt.Errorf("genius search: %w: %w", ErrRequestFailed, urlErr.Err)
	}

	return fmt.Errorf("genius search: %w: %w", ErrRequestFailed, err)
}

// statusError classifies a non-2xx HTTP response. The response body is never
// echoed in the returned error.
func statusError(status int) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("genius search: %w", ErrUnauthorized)
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("genius search: %w", ErrRateLimited)
	case status >= http.StatusInternalServerError:
		return fmt.Errorf("genius search: status %d: %w", status, ErrRequestFailed)
	default:
		return fmt.Errorf("genius search: unexpected status %d: %w", status, ErrRequestFailed)
	}
}

// metaStatusError classifies a non-success meta.status value.
func metaStatusError(status int) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("genius search: %w", ErrUnauthorized)
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("genius search: %w", ErrRateLimited)
	case status >= http.StatusInternalServerError:
		return fmt.Errorf("genius search: status %d: %w", status, ErrRequestFailed)
	default:
		return fmt.Errorf("genius search: meta status %d: %w", status, ErrInvalidResponse)
	}
}

type searchResponse struct {
	Meta struct {
		Status int `json:"status"`
	} `json:"meta"`
	Response *searchResponseBody `json:"response"`
}

type searchResponseBody struct {
	Hits []searchHit `json:"hits"`
}

type searchHit struct {
	Type   string        `json:"type"`
	Index  string        `json:"index"`
	Result *searchResult `json:"result"`
}

type searchResult struct {
	ID                int    `json:"id"`
	Title             string `json:"title"`
	TitleWithFeatured string `json:"title_with_featured"`
	ArtistNames       string `json:"artist_names"`
	PrimaryArtist     struct {
		Name string `json:"name"`
	} `json:"primary_artist"`
	FeaturedArtists []struct {
		Name string `json:"name"`
	} `json:"featured_artists"`
	Album *struct {
		Name string `json:"name"`
	} `json:"album"`
	URL         string `json:"url"`
	LyricsState string `json:"lyrics_state"`
}

// decodeCandidates validates and maps a Genius search response.
func decodeCandidates(body []byte) ([]Candidate, error) {
	var payload searchResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("genius search: decode response: %w", ErrInvalidResponse)
	}

	if payload.Meta.Status < http.StatusOK || payload.Meta.Status > 299 {
		return nil, metaStatusError(payload.Meta.Status)
	}
	if payload.Response == nil {
		return nil, fmt.Errorf("genius search: response is missing: %w", ErrInvalidResponse)
	}
	if payload.Response.Hits == nil {
		return nil, fmt.Errorf("genius search: hits are missing: %w", ErrInvalidResponse)
	}

	candidates := make([]Candidate, 0, len(payload.Response.Hits))
	for _, hit := range payload.Response.Hits {
		if !isSongHit(hit) {
			continue
		}
		if hit.Result == nil {
			return nil, fmt.Errorf("genius search: song hit has no result: %w", ErrInvalidResponse)
		}

		candidate, err := mapCandidate(*hit.Result)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}

	return candidates, nil
}

func isSongHit(hit searchHit) bool {
	return strings.EqualFold(hit.Type, "song") || strings.EqualFold(hit.Index, "song")
}

func mapCandidate(result searchResult) (Candidate, error) {
	title := strings.TrimSpace(result.Title)
	if title == "" {
		return Candidate{}, fmt.Errorf("genius search: song title is blank: %w", ErrInvalidResponse)
	}
	if result.ID <= 0 {
		return Candidate{}, fmt.Errorf("genius search: song id is invalid: %w", ErrInvalidResponse)
	}

	artist := strings.TrimSpace(result.PrimaryArtist.Name)
	if artist == "" {
		artist = strings.TrimSpace(result.ArtistNames)
	}

	featured := make([]string, 0, len(result.FeaturedArtists))
	for _, featuredArtist := range result.FeaturedArtists {
		name := strings.TrimSpace(featuredArtist.Name)
		if name != "" {
			featured = append(featured, name)
		}
	}

	album := ""
	if result.Album != nil {
		album = strings.TrimSpace(result.Album.Name)
	}

	return Candidate{
		ID:                result.ID,
		Title:             title,
		TitleWithFeatured: strings.TrimSpace(result.TitleWithFeatured),
		Artist:            artist,
		FeaturedArtists:   featured,
		Album:             album,
		URL:               strings.TrimSpace(result.URL),
		LyricsState:       strings.TrimSpace(result.LyricsState),
	}, nil
}
