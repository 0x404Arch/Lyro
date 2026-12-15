package domain

import (
	"errors"
	"time"
)

var (
	// ErrSongNotFound indicates that no song matched the requested video.
	ErrSongNotFound = errors.New("song not found")

	// ErrVideoUnavailable indicates that the provider refused to serve the
	// video, for example because it is private, age-restricted or
	// region-locked. It is distinct from ErrSongNotFound because the video may
	// exist even when Lyro cannot read its metadata.
	ErrVideoUnavailable = errors.New("video unavailable")

	// ErrLyricsNotFound indicates that no lyrics were available for a song.
	ErrLyricsNotFound = errors.New("lyrics not found")

	// ErrAmbiguousSongMatch indicates that multiple provider results matched
	// with comparable confidence, so selecting one would be a guess.
	ErrAmbiguousSongMatch = errors.New("ambiguous song match")
)

// Song is a normalized song identity resolved from a YouTube video.
//
// Artist and Album are intentionally left empty by the YouTube metadata
// provider: YouTube video metadata does not reliably expose either, and a
// video's channel is not necessarily the performing artist. The channel's
// display title is recorded in Channel instead. Callers must not assume Artist
// is populated until a provider supplies it.
type Song struct {
	// VideoID is the identifier the song was resolved from.
	VideoID VideoID
	// Title is the video title as reported by the metadata provider.
	Title string
	// Artist is the performing artist, when a provider can determine it.
	Artist string
	// Album is the album the song belongs to, when a provider can determine
	// it.
	Album string
	// Channel is the publishing channel's display title, for example the
	// YouTube channel name.
	Channel string
	// Duration is the song's reported duration.
	Duration time.Duration
}

// Lyrics is the text of a song's lyrics and the source that provided them.
type Lyrics struct {
	// Text is the plain-text lyrics body.
	Text string
	// Source identifies the provider that supplied the lyrics, for example
	// "genius".
	Source string
}
