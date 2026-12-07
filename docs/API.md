# API Integrations

This document records the external APIs and tools Lyro depends on, the fields
Lyro reads, and the behaviour Lyro relies on. Phase 1 uses the external
`yt-dlp` executable for song metadata and the Genius API for song search and
matching. Metadata resolution is wired to the CLI: `lyro <url>` prints the
resolved song fields. Genius search is implemented but not wired to the CLI, and
lyrics retrieval is not implemented yet; the `LyricsProvider` port is defined and
documented below for completeness.

## Credentials

| Variable | Required by | Notes |
| --- | --- | --- |
| `GENIUS_TOKEN` | Genius search client | A Genius client access token. Sent only in the `Authorization` header, never hardcoded, never logged, never echoed in errors, and never placed in the request URL. The client is not wired to the CLI yet. |

Lyro does not read `YOUTUBE_API_KEY` and does not use the YouTube Data API.
YouTube metadata is extracted by an external executable and requires no
credential or Google Cloud project.

## YouTube metadata via yt-dlp

### Runtime dependency

`yt-dlp` is an external executable, not a Go module. It must be installed and
available on `PATH`.

```bash
# macOS
brew install yt-dlp

# Linux (or use your distribution package)
pipx install yt-dlp

# Windows
winget install yt-dlp
```

Lyro requires a current release that supports `--dump-single-json`,
`--ignore-config`, `--no-playlist` and `--no-warnings`. There is no pinned
version. Keep `yt-dlp` current because YouTube extraction changes frequently;
standalone and pip installs can update with `yt-dlp -U`, while package-manager
installs should be updated through the package manager.

### Invocation

```text
yt-dlp --ignore-config --no-playlist --no-warnings --dump-single-json --
       https://www.youtube.com/watch?v=<video-id>
```

| Flag | Purpose |
| --- | --- |
| `--ignore-config` | Prevent user or system configuration from injecting behaviour. |
| `--no-playlist` | Resolve exactly one video even when the URL carries playlist data. |
| `--no-warnings` | Keep stderr free of non-fatal warnings. |
| `--dump-single-json` | Emit one JSON object and do not download media. |
| `--` | Stop option parsing before the URL. |

The video ID comes from `domain.ParseVideoURL`, and the canonical watch URL is
rebuilt with `net/url`. The original user URL, including playlist and tracking
parameters, is never passed to the child process. The adapter is implemented in
`internal/infrastructure/youtube`.

### Response fields used

| yt-dlp field | Domain field | Notes |
| --- | --- | --- |
| `id` | `Song.VideoID` | Must equal the requested ID, otherwise the response is rejected. |
| `title` | `Song.Title` | Trimmed; must be non-blank. |
| `channel` | `Song.Channel` | Trimmed; falls back to `uploader` when empty. Not treated as the artist. |
| `duration` | `Song.Duration` | Number of seconds; must be present and non-negative. |
| — | `Song.Artist` | Intentionally empty; not reliably available. |
| — | `Song.Album` | Intentionally empty; not reliably available. |

### Duration format

`yt-dlp` reports `duration` as a number of seconds, possibly fractional. The
adapter rejects missing, `null`, negative, non-finite and overflowing values.
Fractional seconds are truncated when converted to `time.Duration`. A live or
upcoming stream with no duration is treated as invalid metadata rather than
rendered as `0:00`.

### Error behaviour

| Condition | Provider error | Notes |
| --- | --- | --- |
| Empty video ID | `domain.ErrInvalidVideoID` | Fails before any process is started. |
| `yt-dlp` is missing from `PATH`, or an explicit binary path does not exist | `ErrExecutableNotFound` | Wraps `exec.ErrNotFound` or `fs.ErrNotExist`. |
| Non-zero exit, `WaitDelay` expiry, or another process failure | `ErrExtractionFailed` | Stderr is never echoed. |
| Context canceled | `context.Canceled` | The child is killed and the context error is preserved. |
| Deadline exceeded | `context.DeadlineExceeded` | Includes the provider's 30-second timeout. |
| Invalid JSON, missing or mismatched ID, blank title, missing or invalid duration, or output larger than 8 MiB | `ErrInvalidResponse` | The output cannot be trusted as one song. |

All errors wrap a sentinel with `%w` and lowercase context, so callers branch
with `errors.Is`. Context cancellation and deadlines propagate: a cancelled
extraction satisfies `errors.Is(err, context.Canceled)`.

`yt-dlp` has no stable machine-readable error channel. Lyro therefore does not
map stderr text to `domain.ErrSongNotFound`; a video-unavailable, private or
geo-blocked failure surfaces as `ErrExtractionFailed` instead. This avoids
misclassifying network and access failures as a missing song.

### Request safeguards

- No shell is used. The executable and every argument are passed as separate
  argv entries.
- `--ignore-config` prevents user or system configuration from changing the
  invocation.
- The child receives a minimal environment: `PATH`, home and temporary
  directories, locale, TLS certificate paths, Python UTF-8 settings and proxy
  variables. Application secrets such as `GENIUS_TOKEN` are withheld.
- Stdin is nil, so the child cannot read the terminal.
- The provider applies a 30-second timeout and a 2-second `WaitDelay` for
  inherited pipes.
- Stdout is capped at 8 MiB and stderr at 64 KiB. Overflow is discarded rather
  than blocking the child, and oversized stdout is reported as
  `ErrInvalidResponse`.
- Child stdout and stderr are never logged or echoed in errors.

### Limitations

- `yt-dlp` is a rolling third-party dependency. Extraction can break when
  YouTube changes, so users must keep it current.
- Network access is still required; only the Google API credential and quota are
  removed.
- `yt-dlp` does not reliably identify the performing artist or album. Channel
  titles are artist names in many cases but not all, so Lyro does not guess.
- A playlist-only URL cannot be resolved to a single song; URL parsing rejects
  it before any process is started.
- The reported duration is the video duration, which can include intros,
  outros, or non-music video content.
- `yt-dlp` metadata can be localized by the extractor; Lyro does not request a
  specific locale.
- Process startup adds latency compared with a direct HTTP request. Lyro does
  not retry automatically beyond yt-dlp's own retry behaviour.
- Lyro reads metadata only and does not download media. Users are responsible
  for complying with YouTube's and yt-dlp's terms.
- Metadata lookup does not verify that a video is music, so a valid video URL
  returns whatever metadata yt-dlp reports.

## Genius Search API

### Endpoint

```
GET https://api.genius.com/search
```

| Parameter | Value |
| --- | --- |
| `q` | Cleaned song title plus the artist when confidently known |
| `Authorization` header | `Bearer GENIUS_TOKEN` |
| `Accept` header | `application/json` |

The adapter is implemented in `internal/infrastructure/genius`. `Search`
performs query construction and HTTP; `Match` is a separate pure function so
ranking can be tested without a network or credential.

### Response fields used

| API field | Internal use |
| --- | --- |
| `meta.status` | Must be 2xx; otherwise mapped to an error. |
| `response.hits[].type` / `index` | Hits are accepted only when one identifies a song. |
| `result.id` | Genius song ID retained for the future lyrics milestone. Must be positive. |
| `result.title` | Clean title used for matching. Must be non-blank. |
| `result.title_with_featured` | Alternative title compared when the input carries a featured credit. |
| `result.artist_names` | Fallback artist credit when `primary_artist.name` is empty. |
| `result.primary_artist.name` | Primary artist used for matching. |
| `result.featured_artists[].name` | Featured artists used for matching and credit coverage. |
| `result.album.name` | Album metadata when present; optional. |
| `result.url` | Genius page URL retained for the future lyrics milestone. |
| `result.lyrics_state` | Recorded only; it does **not** mean lyrics are available to Lyro. |

### Matching inputs

- The query uses the title and `Song.Artist` only. The YouTube channel is never
  treated as the artist.
- Common non-content suffixes such as `Official Video`, `Official Audio`,
  `Lyrics`, `Visualizer`, `HD`, `4K` and `M/V` are removed conservatively.
- Version wording such as `Live`, `Acoustic`, `Remix`, `Cover`, `Sped Up` and
  `Slowed` is preserved, as are `feat.`, `ft.` and `featuring` credits.
- A blank title returns `ErrEmptyQuery` before any request.

### Error behaviour

| Condition | Error | Notes |
| --- | --- | --- |
| Empty `hits`, non-song hits only, or no usable song hits | `ErrNoResults`, wrapping `domain.ErrSongNotFound` | The search succeeded but produced nothing usable. |
| Hits exist but none pass the match thresholds | `ErrLowConfidence`, wrapping `domain.ErrSongNotFound` | The best result is not credible. |
| Multiple accepted results within the ambiguity margin | `domain.ErrAmbiguousSongMatch` | Lyro refuses to guess. |
| HTTP 401 or 403 | `ErrUnauthorized` | The token was rejected or lacks access. |
| HTTP 429 | `ErrRateLimited` | No automatic retry. |
| HTTP 5xx or another unexpected non-2xx status | `ErrRequestFailed` | Provider-side failure. |
| Malformed JSON, missing `response`, missing `hits`, malformed song hit, invalid ID, blank title, `meta.status` mismatch, or a body larger than 1 MiB | `ErrInvalidResponse` | The response cannot be trusted. |
| Blank access token at construction | `ErrMissingToken` | Fails before any request. |
| Blank search title | `ErrEmptyQuery` | Fails before any request. |

All errors wrap a sentinel with `%w` and lowercase context, so callers branch
with `errors.Is`. Context cancellation and deadlines propagate: a cancelled
request satisfies `errors.Is(err, context.Canceled)`. Errors never include the
token, request URL, search terms or response body.

### Request safeguards

- The token is sent only in the `Authorization` header.
- The HTTP client uses a 10-second timeout when the caller supplies none.
- Response bodies are bounded to 1 MiB; larger bodies are rejected instead of
  buffered.
- Non-2xx status is classified before decoding; `meta.status` is validated even
  after a 2xx HTTP response.
- Response bodies are closed on every path.
- Transport errors unwrap `*url.Error` so the request URL and search terms are
  not echoed.
- Non-song hits are filtered; malformed song hits are rejected rather than
  silently skipped.

### Limitations

- The public Genius API does **not** return full lyrics. Lyro does not scrape
  lyrics or bypass access controls.
- Search result ordering is controlled by Genius and is never used to select a
  match.
- The API's terms prohibit commercial use without a license.
- Rate limits are not fully documented. Lyro handles `429` and does not retry
  automatically.
- Optional fields such as `album`, `featured_artists` and
  `title_with_featured` may be absent.
- Duplicate songs and multiple versions are common; matching deduplicates hits
  and treats close contenders as ambiguous.
- Most YouTube metadata has no artist, so matching is often title-only. The
  matcher deliberately prefers ambiguity or no-match over a confident wrong
  choice.
- Matching normalizes Unicode but does not transliterate; accented and
  unaccented variants may score lower.

## Lyrics providers

No lyrics provider is implemented in this milestone. Genius search and matching
exist, but full lyrics are not available through the public API. The
application layer still depends on the unused `application.LyricsProvider`
port:

```go
Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error)
```

The single method intentionally hides provider-specific song search, result
matching and retrieval, so provider identifiers (for example a Genius song ID)
never reach the application layer. Implementations must return an error
wrapping `domain.ErrLyricsNotFound` when no lyrics are available, and the
lookup use case rejects blank lyrics text regardless of the returned error.

See `docs/decisions/0002-lookup-and-youtube-metadata.md` for the lookup and
metadata rationale, `docs/decisions/0003-genius-search-and-matching.md` for the
Genius search and matching decision, and
`docs/decisions/0005-yt-dlp-metadata-extraction.md` for the decision to replace
the YouTube Data API with `yt-dlp`.
