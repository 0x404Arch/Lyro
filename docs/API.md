# API Integrations

This document records the external APIs Lyro depends on, the fields Lyro reads,
and the behaviour Lyro relies on. Phase 1 uses the YouTube Data API v3 for song
metadata and the Genius API for song search and matching. Metadata resolution is
wired to the CLI: `lyro <url>` prints the resolved song fields. Genius search is
implemented but not wired to the CLI, and lyrics retrieval is not implemented
yet; the `LyricsProvider` port is defined and documented below for completeness.

## Credentials

| Variable | Required by | Notes |
| --- | --- | --- |
| `YOUTUBE_API_KEY` | YouTube metadata provider | A YouTube Data API v3 key. Supplied by the caller, never hardcoded, never logged, never echoed in errors. |
| `GENIUS_TOKEN` | Genius search client | A Genius client access token. Sent only in the `Authorization` header, never hardcoded, never logged, never echoed in errors, and never placed in the request URL. The client is not wired to the CLI yet. |

The API key is part of the request query string, so the adapter never includes
the request URL in an error message. Transport failures are unwrapped with
`*url.Error` and only the underlying cause is reported.

## YouTube Data API v3

### Endpoint

```
GET https://youtube.googleapis.com/youtube/v3/videos
```

| Parameter | Value |
| --- | --- |
| `part` | `snippet,contentDetails` |
| `id` | the YouTube video ID extracted from the user's URL |
| `key` | `YOUTUBE_API_KEY` |

The adapter sends `Accept: application/json` and is implemented in
`internal/infrastructure/youtube`.

### Response fields used

| API field | Domain field | Notes |
| --- | --- | --- |
| `items[0].id` | `Song.VideoID` | Must equal the requested ID, otherwise the response is rejected. |
| `items[0].snippet.title` | `Song.Title` | Trimmed; must be non-blank. |
| `items[0].snippet.channelTitle` | `Song.Channel` | Trimmed. Not treated as the artist. |
| `items[0].contentDetails.duration` | `Song.Duration` | ISO 8601, for example `PT3M33S`. |
| — | `Song.Artist` | Intentionally empty; not reliably available. |
| — | `Song.Album` | Intentionally empty; not reliably available. |

### Duration format

YouTube emits the ISO 8601 form `P[nD][T[nH][nM][nS]]`, for example `PT3M33S`,
`PT1H2M10S`, `P1DT2H`, or `PT45S`. The parser accepts only uppercase `D`, `H`,
`M` and `S` designators, requires them to be ordered and unique, and rejects
weeks, years, months, fractional seconds, signs and values that overflow
`time.Duration`. No third-party dependency is used.

### Error behaviour

| Condition | Provider error | Notes |
| --- | --- | --- |
| `items` is empty | `domain.ErrSongNotFound` | The API returns an empty array rather than an error for nonexistent or inaccessible videos. |
| HTTP 401 | `ErrUnauthorized` | The API key was rejected. |
| HTTP 403 with `error.errors[].reason` = `quotaExceeded` or `rateLimitExceeded` | `ErrRateLimited` | Quota exhausted or requests throttled. |
| HTTP 403 otherwise | `ErrUnauthorized` | Authorization failure. |
| HTTP 429 | `ErrRateLimited` | Explicit throttling response. |
| Any other non-2xx status, including 5xx | `ErrRequestFailed` | Provider-side failure. Response bodies are never echoed. |
| Malformed JSON, wrong item count, mismatched ID, blank title, unparseable duration, or a body larger than 1 MiB | `ErrInvalidResponse` | The response cannot be trusted as one song. |

All errors wrap a sentinel with `%w` and lowercase context, so callers branch
with `errors.Is`. Context cancellation and deadlines propagate: a cancelled
request satisfies `errors.Is(err, context.Canceled)`.

### Request safeguards

- The HTTP client uses a 10-second timeout when the caller supplies none.
- The response body is bounded to 1 MiB; larger bodies are rejected instead of
  buffered.
- Response bodies are closed on every path.
- The API key is never included in logs, errors, or returned values.

### Limitations

- The YouTube Data API does not reliably expose artist or album. Channel titles
  are artist names in many cases but not all, so Lyro does not guess.
- Titles and channel names are localized by YouTube according to request
  metadata and region. Lyro sends no `hl`/`regionCode`, so the API default
  applies, and titles may differ from what a user sees in their own locale.
- A playlist-only URL cannot be resolved to a single song; URL parsing rejects
  it before any API call.
- `contentDetails.duration` is the video duration, which can include intros,
  outros, or non-music video content.
- The API key quota is shared across the project that owns the key. Quota
  exhaustion surfaces as `ErrRateLimited`; Lyro does not retry automatically.
- Metadata lookup does not verify that a video is music, so a valid video URL
  returns whatever metadata YouTube reports.
- `lyro <url>` resolves and prints metadata, but it does not retrieve lyrics or
  launch a TUI yet.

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
- Non-content bracketed segments and separator-delimited trailing suffixes such
  as `(Official Video)`, `[Official Audio]`, `(Lyrics)`, `(Visualizer)`, `(HD)`,
  `(4K)` and `(M/V)` are removed conservatively. Bare trailing words are kept.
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
- Matching preserves Unicode but does not apply Unicode normalization or
  transliteration; composed/decomposed and accented/unaccented variants may
  score lower.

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
metadata rationale, and `docs/decisions/0003-genius-search-and-matching.md` for
the Genius search and matching decision.
