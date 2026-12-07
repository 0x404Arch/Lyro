// Package domain contains Lyro's core entities and business rules.
package domain

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	minVideoIDLength = 11
	maxVideoIDLength = 64
)

var (
	// ErrInvalidURL indicates that the supplied value is not a supported
	// YouTube URL structure.
	ErrInvalidURL = errors.New("invalid youtube url")

	// ErrUnsupportedHost indicates that the URL host is not a supported
	// YouTube host.
	ErrUnsupportedHost = errors.New("unsupported youtube host")

	// ErrMissingVideoID indicates that a supported URL form did not contain
	// a video ID.
	ErrMissingVideoID = errors.New("missing youtube video id")

	// ErrInvalidVideoID indicates that an extracted video ID has an invalid
	// shape.
	ErrInvalidVideoID = errors.New("invalid youtube video id")
)

// VideoID identifies a YouTube video.
//
// Video IDs are case-sensitive and should be produced by ParseVideoURL.
type VideoID string

// String returns the video ID as a string.
func (id VideoID) String() string {
	return string(id)
}

type hostKind uint8

const (
	hostUnknown hostKind = iota
	hostYouTube
	hostYouTubeMusic
	hostYoutuBe
)

// ParseVideoURL validates a supported YouTube or YouTube Music URL and returns
// its video ID. It performs no network I/O.
func ParseVideoURL(raw string) (VideoID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("parse youtube url: empty input: %w", ErrInvalidURL)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse youtube url: %w", ErrInvalidURL)
	}

	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return "", fmt.Errorf("parse youtube url: unsupported scheme %q: %w", u.Scheme, ErrInvalidURL)
	}

	if u.Opaque != "" {
		return "", fmt.Errorf("parse youtube url: opaque url: %w", ErrInvalidURL)
	}
	if u.Host == "" {
		return "", fmt.Errorf("parse youtube url: missing host: %w", ErrInvalidURL)
	}
	if u.User != nil {
		return "", fmt.Errorf("parse youtube url: credentials are not allowed: %w", ErrInvalidURL)
	}
	if u.Host != u.Hostname() {
		return "", fmt.Errorf("parse youtube url: explicit ports are not allowed: %w", ErrInvalidURL)
	}

	host := normalizeHost(u.Hostname())
	kind, ok := hostKindFor(host)
	if !ok {
		return "", fmt.Errorf("parse youtube url: unsupported host %q: %w", host, ErrUnsupportedHost)
	}

	var id string
	switch kind {
	case hostYouTube, hostYouTubeMusic:
		id, err = idFromYouTubeURL(u, kind)
	case hostYoutuBe:
		id, err = idFromShortLink(u.Path)
	}
	if err != nil {
		return "", err
	}

	if !isValidVideoID(id) {
		return "", fmt.Errorf("parse youtube url: invalid video id %q: %w", id, ErrInvalidVideoID)
	}

	return VideoID(id), nil
}

func normalizeHost(host string) string {
	host = strings.ToLower(host)
	return strings.TrimSuffix(host, ".")
}

func hostKindFor(host string) (hostKind, bool) {
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		return hostYouTube, true
	case "music.youtube.com":
		return hostYouTubeMusic, true
	case "youtu.be":
		return hostYoutuBe, true
	default:
		return hostUnknown, false
	}
}

func idFromYouTubeURL(u *url.URL, kind hostKind) (string, error) {
	path := strings.TrimSuffix(u.Path, "/")

	if path == "/watch" {
		return idFromWatchQuery(u.RawQuery)
	}
	if kind == hostYouTubeMusic {
		return "", fmt.Errorf("parse youtube url: unsupported path %q: %w", u.Path, ErrInvalidURL)
	}
	return idFromShortsPath(path)
}

func idFromWatchQuery(rawQuery string) (string, error) {
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", fmt.Errorf("parse youtube url: invalid query: %w", ErrInvalidURL)
	}

	ids, ok := values["v"]
	if !ok || len(ids) == 0 {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}
	if len(ids) > 1 {
		return "", fmt.Errorf("parse youtube url: multiple video ids: %w", ErrInvalidURL)
	}
	if ids[0] == "" {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}

	return ids[0], nil
}

func idFromShortsPath(path string) (string, error) {
	if path == "/shorts" {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}

	const prefix = "/shorts/"
	if !strings.HasPrefix(path, prefix) {
		return "", fmt.Errorf("parse youtube url: unsupported path %q: %w", path, ErrInvalidURL)
	}

	id := strings.TrimPrefix(path, prefix)
	if id == "" {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}
	if strings.Contains(id, "/") {
		return "", fmt.Errorf("parse youtube url: unsupported path: %w", ErrInvalidURL)
	}

	return id, nil
}

func idFromShortLink(path string) (string, error) {
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}
	if !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("parse youtube url: unsupported path %q: %w", path, ErrInvalidURL)
	}

	id := strings.TrimPrefix(path, "/")
	if id == "" {
		return "", fmt.Errorf("parse youtube url: missing video id: %w", ErrMissingVideoID)
	}
	if strings.Contains(id, "/") {
		return "", fmt.Errorf("parse youtube url: unsupported path: %w", ErrInvalidURL)
	}

	return id, nil
}

func isValidVideoID(id string) bool {
	if len(id) < minVideoIDLength || len(id) > maxVideoIDLength {
		return false
	}

	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' {
			continue
		}
		return false
	}

	return true
}
