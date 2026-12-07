// Package youtube implements Lyro's YouTube Data API v3 metadata provider.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

const (
	// defaultBaseURL is the YouTube Data API v3 videos resource endpoint.
	defaultBaseURL = "https://youtube.googleapis.com/youtube/v3/videos"

	// defaultTimeout bounds a single metadata request when the caller does not
	// supply an HTTP client.
	defaultTimeout = 10 * time.Second

	// maxResponseBytes bounds how many response body bytes are read.
	maxResponseBytes = 1 << 20 // 1 MiB

	// requestedParts is the set of resource parts the provider needs.
	requestedParts = "snippet,contentDetails"
)

var (
	// ErrMissingAPIKey indicates that no YouTube Data API key was configured.
	ErrMissingAPIKey = errors.New("missing youtube api key")

	// ErrRequestFailed indicates that the request could not be completed,
	// including transport failures and provider-side server errors.
	ErrRequestFailed = errors.New("youtube request failed")

	// ErrRateLimited indicates that the request was rejected because of API
	// quota or rate limiting.
	ErrRateLimited = errors.New("youtube rate limited")

	// ErrUnauthorized indicates that the API key was rejected.
	ErrUnauthorized = errors.New("youtube unauthorized")

	// ErrInvalidResponse indicates that the response could not be interpreted
	// as exactly one valid song.
	ErrInvalidResponse = errors.New("invalid youtube response")
)

// MetadataProvider resolves YouTube video IDs into songs using the YouTube
// Data API v3.
//
// The provider maps snippet.title to Song.Title, snippet.channelTitle to
// Song.Channel and contentDetails.duration to Song.Duration. Song.Artist and
// Song.Album are left empty because the API does not reliably expose them.
type MetadataProvider struct {
	apiKey  string
	client  *http.Client
	baseURL string
}

var _ application.MetadataProvider = (*MetadataProvider)(nil)

// NewMetadataProvider constructs a MetadataProvider. The API key is trimmed
// and must not be blank. A nil client is replaced by an http.Client with a
// 10-second timeout.
func NewMetadataProvider(apiKey string, client *http.Client) (*MetadataProvider, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("new youtube metadata provider: %w", ErrMissingAPIKey)
	}
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}

	return &MetadataProvider{
		apiKey:  apiKey,
		client:  client,
		baseURL: defaultBaseURL,
	}, nil
}

// Song resolves the song metadata for id.
//
// It returns an error wrapping domain.ErrSongNotFound when YouTube reports no
// matching video. Errors never contain the API key or the request URL.
func (p *MetadataProvider) Song(ctx context.Context, id domain.VideoID) (domain.Song, error) {
	if id == "" {
		return domain.Song{}, fmt.Errorf("youtube song: %w", domain.ErrInvalidVideoID)
	}

	body, err := p.fetch(ctx, id)
	if err != nil {
		return domain.Song{}, err
	}

	return decodeSong(id, body)
}

// fetch performs the videos request and returns a bounded response body.
func (p *MetadataProvider) fetch(ctx context.Context, id domain.VideoID) ([]byte, error) {
	endpoint, err := url.Parse(p.baseURL)
	if err != nil {
		return nil, fmt.Errorf("youtube song: build request: %w", ErrRequestFailed)
	}
	query := endpoint.Query()
	query.Set("part", requestedParts)
	query.Set("id", id.String())
	query.Set("key", p.apiKey)
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("youtube song: build request: %w", ErrRequestFailed)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, transportError(err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode > 299 {
		return nil, statusError(resp)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("youtube song: read response: %w", ErrRequestFailed)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("youtube song: response exceeds %d bytes: %w", maxResponseBytes, ErrInvalidResponse)
	}

	return body, nil
}

// transportError wraps a transport failure while dropping the request URL,
// which carries the API key, from the reported message.
func transportError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return fmt.Errorf("youtube song: %w: %w", ErrRequestFailed, urlErr.Err)
	}

	return fmt.Errorf("youtube song: %w: %w", ErrRequestFailed, err)
}

// statusError classifies a non-2xx response. The response body is inspected
// for quota reasons but is never echoed in the returned error.
func statusError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))

	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return fmt.Errorf("youtube song: %w", ErrRateLimited)
	case http.StatusUnauthorized:
		return fmt.Errorf("youtube song: %w", ErrUnauthorized)
	case http.StatusForbidden:
		if hasQuotaReason(body) {
			return fmt.Errorf("youtube song: %w", ErrRateLimited)
		}
		return fmt.Errorf("youtube song: %w", ErrUnauthorized)
	default:
		return fmt.Errorf("youtube song: unexpected status %d: %w", resp.StatusCode, ErrRequestFailed)
	}
}

// hasQuotaReason reports whether an error payload carries a quota or rate
// limit reason.
func hasQuotaReason(body []byte) bool {
	var payload struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}

	for _, apiErr := range payload.Error.Errors {
		switch apiErr.Reason {
		case "quotaExceeded", "rateLimitExceeded":
			return true
		}
	}

	return false
}

// decodeSong maps the videos response into a domain song.
func decodeSong(id domain.VideoID, body []byte) (domain.Song, error) {
	var payload struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title        string `json:"title"`
				ChannelTitle string `json:"channelTitle"`
			} `json:"snippet"`
			ContentDetails struct {
				Duration string `json:"duration"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return domain.Song{}, fmt.Errorf("youtube song: decode response: %w", ErrInvalidResponse)
	}

	switch len(payload.Items) {
	case 0:
		return domain.Song{}, fmt.Errorf("youtube song: %w", domain.ErrSongNotFound)
	case 1:
	default:
		return domain.Song{}, fmt.Errorf(
			"youtube song: expected one item, got %d: %w",
			len(payload.Items), ErrInvalidResponse,
		)
	}

	item := payload.Items[0]
	if item.ID != id.String() {
		return domain.Song{}, fmt.Errorf("youtube song: response id does not match request: %w", ErrInvalidResponse)
	}

	title := strings.TrimSpace(item.Snippet.Title)
	if title == "" {
		return domain.Song{}, fmt.Errorf("youtube song: response title is blank: %w", ErrInvalidResponse)
	}

	duration, err := parseISODuration(item.ContentDetails.Duration)
	if err != nil {
		return domain.Song{}, fmt.Errorf("youtube song: invalid duration: %w: %w", ErrInvalidResponse, err)
	}

	return domain.Song{
		VideoID:  id,
		Title:    title,
		Channel:  strings.TrimSpace(item.Snippet.ChannelTitle),
		Duration: duration,
	}, nil
}

const (
	rankDay = iota
	rankHour
	rankMinute
	rankSecond
)

// parseISODuration parses the subset of ISO 8601 durations that the YouTube
// Data API emits: P[nD][T[nH][nM][nS]].
//
// Designators must be uppercase, ordered and unique. Weeks, years, months,
// fractional seconds, signs and values that overflow time.Duration are
// rejected.
func parseISODuration(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, errors.New("duration is empty")
	}
	if raw[0] != 'P' {
		return 0, errors.New("duration must start with P")
	}

	rest := raw[1:]
	if rest == "" {
		return 0, errors.New("duration has no components")
	}

	var (
		total    int64
		inTime   bool
		lastRank = -1
	)

	for rest != "" {
		if rest[0] == 'T' {
			if inTime {
				return 0, errors.New("duplicate time designator")
			}
			inTime = true
			rest = rest[1:]
			if rest == "" {
				return 0, errors.New("time designator has no components")
			}
			continue
		}

		value, unit, remainder, err := splitComponent(rest)
		if err != nil {
			return 0, err
		}
		rest = remainder

		rank, factor, ok := durationUnit(unit)
		if !ok {
			return 0, fmt.Errorf("unsupported duration designator %q", string(unit))
		}
		if rank == rankDay && inTime {
			return 0, errors.New("day designator is not valid after T")
		}
		if rank != rankDay && !inTime {
			return 0, fmt.Errorf("designator %q is only valid after T", string(unit))
		}
		if rank <= lastRank {
			return 0, fmt.Errorf("designator %q is duplicated or out of order", string(unit))
		}
		lastRank = rank

		seconds, ok := mulInt64(value, factor)
		if !ok {
			return 0, errors.New("duration overflows")
		}
		total, ok = addInt64(total, seconds)
		if !ok {
			return 0, errors.New("duration overflows")
		}
	}

	if total > math.MaxInt64/int64(time.Second) {
		return 0, errors.New("duration overflows")
	}

	return time.Duration(total) * time.Second, nil
}

// splitComponent splits a leading "<number><designator>" pair from s.
func splitComponent(s string) (value int64, unit byte, rest string, err error) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, 0, "", errors.New("duration component is missing a number")
	}
	if i == len(s) {
		return 0, 0, "", errors.New("duration component is missing a designator")
	}

	value, err = strconv.ParseInt(s[:i], 10, 64)
	if err != nil {
		return 0, 0, "", fmt.Errorf("duration component %q is not a valid number", s[:i])
	}

	return value, s[i], s[i+1:], nil
}

// durationUnit maps a designator to its order rank and length in seconds.
func durationUnit(unit byte) (rank int, seconds int64, ok bool) {
	switch unit {
	case 'D':
		return rankDay, 86400, true
	case 'H':
		return rankHour, 3600, true
	case 'M':
		return rankMinute, 60, true
	case 'S':
		return rankSecond, 1, true
	default:
		return 0, 0, false
	}
}

// mulInt64 multiplies two non-negative values, reporting overflow.
func mulInt64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > math.MaxInt64/b {
		return 0, false
	}

	return a * b, true
}

// addInt64 adds two non-negative values, reporting overflow.
func addInt64(a, b int64) (int64, bool) {
	if a > math.MaxInt64-b {
		return 0, false
	}

	return a + b, true
}
