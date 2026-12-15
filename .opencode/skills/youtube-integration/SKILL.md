---
name: youtube-integration
description: Use when parsing YouTube or YouTube Music URLs, extracting video IDs, or resolving video metadata for Lyro.
---

# YouTube Integration

## Purpose

Convert a supported YouTube URL into a stable video identifier and retrieve the
metadata needed to search for the corresponding song.

## Scope

Phase 1 uses YouTube as the source of the submitted video URL and metadata. It
does not download or play audio.

YouTube metadata is resolved with the `github.com/0x404Arch/yt-dlp-go` Go
library. Lyro does **not** shell out to the `yt-dlp` executable, does not use the
YouTube Data API and must never require a `YOUTUBE_API_KEY` or a Google Cloud
project.

## URL Parsing

- Use `net/url` and explicit host/path/query validation.
- Support only URL forms deliberately covered by tests, such as:
  - `youtube.com/watch?v=<id>`
  - `www.youtube.com/watch?v=<id>`
  - `music.youtube.com/watch?v=<id>`
  - `youtu.be/<id>`
  - Optionally, documented `/shorts/<id>` URLs if the product chooses to support them.
- Normalize host casing and handle an optional `www.` prefix.
- Validate that the extracted video ID is non-empty and has an expected shape; avoid overly restrictive assumptions unless supported by provider documentation.
- Reject unrelated domains that merely contain the word `youtube`.
- Ignore unrelated tracking parameters.
- Return a clear validation error rather than an empty ID.

Keep URL parsing as a pure function with table-driven tests. Do not mix URL
parsing with metadata resolution.

## Metadata Resolution with yt-dlp-go

- Inject the library's client behind a small local interface so tests can use a
  fake and ordinary unit tests need no network access.
- Pass only the already-validated video ID to `Client.GetVideo`. Never forward
  the original user URL, which may carry playlist or tracking parameters.
- Inject an `http.Client` with an explicit timeout; the library's default is
  60 seconds. The provider also wraps the caller's context with a 30-second
  budget.
- Accept the library's metadata-only fallback: `GetVideo` can return a usable
  `*Video` together with a non-nil error when no client yielded downloadable
  formats. Phase 1 needs metadata only, so validate the video and ignore the
  format error.

Map the library fields into the internal model:

| Library field | Domain field | Rule |
| --- | --- | --- |
| `Video.ID` | `Song.VideoID` | Must equal the requested ID. |
| `Video.Title` | `Song.Title` | Trimmed; must be non-blank. |
| `Video.Author` | `Song.Channel` | Trimmed; the channel author, not necessarily the artist. |
| `Video.Duration` | `Song.Duration` | A `time.Duration`; must be positive. Missing `lengthSeconds` becomes zero and is rejected. |
| — | `Song.Artist`, `Song.Album` | Intentionally left empty. |

Do not assume the YouTube channel name is the artist name. Do not guess artist
or album metadata.

## Error Classification

- Preserve `context.Canceled` and `context.DeadlineExceeded` so callers can
  branch with `errors.Is`. Check the context explicitly, because a killed
  request may report a transport error instead.
- Map `*ytdlp.PlayabilityError` to `domain.ErrVideoUnavailable` (private,
  age-restricted, region-locked or bot check).
- Map `*ytdlp.HTTPError` and other unexpected library failures to
  `ErrRequestFailed`.
- Map `ytdlp.ErrInvalidVideoID` to `domain.ErrInvalidVideoID`.
- Treat a mismatched ID, blank title, non-positive duration or empty response as
  `ErrInvalidResponse`.
- Use `errors.As`, not string matching, because the library joins per-client
  failures with `errors.Join`.
- Check HTTP errors before playability errors: a joined error can contain both,
  and a rejected request is not conclusive evidence that the video is
  unavailable.
- Do not retry permanent failures automatically.

## Dependency and Policy

`github.com/0x404Arch/yt-dlp-go` is a standard-library-only Go module, pinned in
`go.mod`. It is an unofficial, reverse-engineered InnerTube client: client
versions go stale and YouTube may require new tokens, so upgrade deliberately
and re-run the metadata tests. Lyro reads metadata only; it does not download
media or bypass access restrictions.

## Testing

Inject a fake video client. Never require network access or real credentials in
ordinary unit tests.

Cover:

- Successful metadata extraction.
- That only the validated video ID is passed to the client.
- The metadata-only fallback with a non-nil format error.
- An invalid or empty video ID, with no client call.
- A mismatched or missing ID, blank title and non-positive duration.
- Context cancellation and the provider timeout.
- Every error classification and the precedence of HTTP over playability.
- Errors never contain the video ID or a raw URL.
