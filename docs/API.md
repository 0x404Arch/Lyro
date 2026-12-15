# API Integrations

This document records the external APIs and tools Lyro depends on, the fields
Lyro reads, and the behaviour Lyro relies on. Phase 1 uses the `yt-dlp-go`
library for song metadata, the Genius API for song search and matching, and the
matched Genius song page for full lyrics. The whole flow is wired to the CLI:
`lyro` opens the interactive URL prompt, `lyro <url>` opens the interactive
interface with a song loading, and `--no-tui` or non-terminal output prints the
resolved song fields followed by its lyrics. The TUI reaches providers only
through `application.LookupService`; it makes no HTTP requests itself. See ADR
0007 for lyrics retrieval and ADR 0008 for the TUI decision.

## Credentials

| Variable | Required by | Notes |
| --- | --- | --- |
| `GENIUS_TOKEN` | Genius search client | A Genius client access token. Sent only in the `Authorization` header of the search request, never hardcoded, never logged, never echoed in errors, and never placed in a request URL. It is never sent when fetching a song page. |

Lyro does not read `YOUTUBE_API_KEY` and does not use the YouTube Data API.
YouTube metadata comes from the `yt-dlp-go` library and requires no credential
or Google Cloud project.

## YouTube metadata via yt-dlp-go

### Dependency

YouTube metadata is resolved with `github.com/0x404Arch/yt-dlp-go`, a
standard-library-only Go module. Lyro does not shell out to the `yt-dlp`
executable, does not need Python, and does not use the YouTube Data API or a
Google API key. The module is pinned in `go.mod`; upgrade it deliberately and
re-run the metadata tests.

### How it works

The adapter calls `Client.GetVideo` with the video ID produced by
`domain.ParseVideoURL`. The library POSTs to YouTube's InnerTube `/player`
endpoint using first-party client profiles and returns video details plus
downloadable formats. Lyro uses only the metadata; it never downloads media.

The adapter is implemented in `internal/infrastructure/youtube`.

### Response fields used

| Library field | Domain field | Notes |
| --- | --- | --- |
| `Video.ID` | `Song.VideoID` | Must equal the requested ID, otherwise the response is rejected. |
| `Video.Title` | `Song.Title` | Trimmed; must be non-blank. |
| `Video.Author` | `Song.Channel` | Trimmed; the channel author, not necessarily the performing artist. |
| `Video.Duration` | `Song.Duration` | A `time.Duration`; must be positive. Missing `lengthSeconds` becomes zero and is rejected. |
| — | `Song.Artist` | Intentionally empty; the player response does not reliably identify the performing artist. |
| — | `Song.Album` | Intentionally empty; not available from the player response. |

### Metadata-only fallback

`GetVideo` can return a usable `*Video` together with a non-nil error when no
client yielded downloadable formats. Lyro only needs metadata, so it accepts a
valid fallback and ignores the format error. If the fallback metadata is
invalid, the response is rejected.

### Error behaviour

| Condition | Provider error | Notes |
| --- | --- | --- |
| Empty video ID | `domain.ErrInvalidVideoID` | Fails before any request is made. |
| YouTube refuses the video (private, age-restricted, region-locked, bot check) | `domain.ErrVideoUnavailable` | Wraps `*ytdlp.PlayabilityError`. |
| Transport failure, non-200 HTTP status, no formats and no fallback, or an unexpected library error | `ErrRequestFailed` | Wraps the library error. |
| Invalid or mismatched ID, blank title, missing or non-positive duration, or an empty response | `ErrInvalidResponse` | The metadata cannot be trusted as one song. |
| Context canceled | `context.Canceled` | Preserved so callers can branch with `errors.Is`. |
| Deadline exceeded | `context.DeadlineExceeded` | Includes the provider's 30-second timeout. |

HTTP failures are classified before playability failures because a joined error
can contain both, and a rejected request is not conclusive evidence that the
video is unavailable. Errors never include the raw URL; the adapter passes the
validated video ID to the library.

All errors wrap a sentinel with `%w`, so callers branch with `errors.Is`.

### Request safeguards

- Only the validated video ID is sent; the original URL and its playlist or
  tracking parameters are never forwarded.
- The HTTP client has an explicit timeout. The provider also wraps the caller's
  context with a 30-second timeout.
- Context cancellation and deadlines propagate.
- The response is validated before it reaches the domain.
- Raw provider payloads and URLs are never logged or echoed in errors.

### Limitations

- The library is an unofficial, reverse-engineered InnerTube client. YouTube can
  change client versions or require new tokens; expect periodic upgrades.
- The library does not implement signature or `n`-parameter deciphering, so some
  formats may be ciphered. Lyro does not download media, so this does not affect
  metadata.
- The player response identifies the channel author, not necessarily the
  performing artist, and does not provide album metadata. Lyro does not guess.
- A playlist-only URL cannot be resolved to a single song; URL parsing rejects
  it before any request is made.
- The reported duration is the video duration, which can include intros,
  outros, or non-music video content.
- Metadata lookup does not verify that a video is music.
- Lyro reads metadata only and does not download media. Users are responsible
  for complying with YouTube's terms and applicable law.

## Genius Search API

### Endpoint

```
GET https://api.genius.com/search
```

| Parameter | Value |
| --- | --- |
| `q` | Cleaned song title plus the artist when known, or the artist credit the title itself states |
| `Authorization` header | `Bearer GENIUS_TOKEN` |
| `Accept` header | `application/json` |

The adapter is implemented in `internal/infrastructure/genius`. `Search`
performs query construction and HTTP; `Match` is a separate pure function so
ranking can be tested without a network or credential. When the first request
returns no usable song hits, `Search` retries once with a looser query; other
failures are never retried.

### Response fields used

| API field | Internal use |
| --- | --- |
| `meta.status` | Must be 2xx; otherwise mapped to an error. |
| `response.hits[].type` / `index` | Hits are accepted only when one identifies a song. |
| `result.id` | Genius song ID retained as part of the candidate. Must be positive. |
| `result.title` | Clean title used for matching. Must be non-blank. |
| `result.title_with_featured` | Alternative title compared when the input carries a featured credit. |
| `result.artist_names` | Fallback artist credit when `primary_artist.name` is empty. |
| `result.primary_artist.name` | Primary artist used for matching. |
| `result.featured_artists[].name` | Featured artists used for matching and credit coverage. |
| `result.album.name` | Album metadata when present; optional. |
| `result.url` | Genius song page URL used to fetch the full lyrics. |
| `result.lyrics_state` | Recorded only; it does **not** mean lyrics are available to Lyro. |

### Matching inputs

- The query uses the title plus `Song.Artist` when the metadata supplies one.
- When `Song.Artist` is empty, a leading `Artist - Song` credit is used only if
  it names the video's channel, ignoring spaces and packaging words such as
  `VEVO`, `Official`, `Topic`, `Music`, `Records`, `Channel`, `TV` and
  `YouTube`. The channel is never used as the artist on its own.
- Non-content packaging such as `Official Video`, `Official Audio`, `Lyrics`,
  `Visualizer`, `HD`, `4K`, `Remastered`, `Explicit` and `M/V` is removed
  conservatively, including release years.
- Version wording such as `Live`, `Acoustic`, `Remix`, `Cover`, `Sped Up` and
  `Slowed` is preserved.
- `feat.`, `ft.` and `featuring` credits are removed from the query text but
  still feed matching, which reads the raw title.
- Matching scores a title as given, as `Artist - Song` and as `Song - Artist`,
  keeping the reading that best explains each candidate.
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

- The public Genius API does **not** return full lyrics. Lyro reads the matched
  song page for the lyrics text, as described below.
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

## Genius Song Pages (full lyrics)

### Endpoint

```
GET https://genius.com/<artist-song-slug>
```

The URL is the `result.url` of the single candidate accepted by `Match`. Lyro
does not construct page URLs itself, does not follow arbitrary links, and never
forwards the user's YouTube URL to Genius.

### Extraction

The adapter is implemented in `internal/infrastructure/genius/lyrics.go`. It
composes `Search → Match → fetch page → extract`, satisfying
`application.LyricsProvider`:

```go
Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error)
```

The page is parsed with `golang.org/x/net/html`. Lyrics are read from the
outermost `div[data-lyrics-container="true"]` elements, falling back to the
`Lyrics__Container` styling class used by older pages. Within a container:

- `<br>` advances a line, so consecutive breaks preserve the blank lines between
  song sections.
- Block elements become line boundaries.
- `data-exclude-from-selection` subtrees and the lyrics header class are skipped,
  so contributor chrome such as "Read More" is never included.
- `script`, `style`, `noscript`, `template` and `svg` subtrees are skipped.
- Source indentation is collapsed to single spaces, while spaces between inline
  elements are preserved, so the output is not polluted by page formatting.
- Runs of blank lines are collapsed; leading and trailing whitespace is removed.
- Multiple lyrics containers are joined with one blank line.

`lyrics_state` is **not** treated as proof that the page yields lyrics; a page
without a non-empty container returns `domain.ErrLyricsNotFound`.

### Error behaviour

| Condition | Error | Notes |
| --- | --- | --- |
| Search or match failure | Wrapped search/match sentinel | See the search section above. |
| No lyrics container, or all containers empty | `ErrLyricsUnavailable`, wrapping `domain.ErrLyricsNotFound` | The page was fetched but had nothing usable. |
| HTTP 401 or 403 | `ErrLyricsUnauthorized` | Genius refused the page request. |
| HTTP 429 | `ErrLyricsRateLimited` | No automatic retry. |
| HTTP 5xx or another non-2xx status | `ErrLyricsRequestFailed` | Provider-side failure. |
| Transport failure | `ErrLyricsRequestFailed` | The request URL is dropped from the message. |
| Non-`genius.com` scheme/host, userinfo, relative URL, or malformed URL | `ErrLyricsInvalidResponse` | The page is not fetched. |
| Page larger than 4 MiB, or unparseable HTML | `ErrLyricsInvalidResponse` | The response cannot be trusted. |
| Context canceled or deadline exceeded | `context.Canceled` / `context.DeadlineExceeded` | Preserved for `errors.Is`. |

Errors never include the access token, the song page URL or the page body.

### Request safeguards

- Only an absolute HTTPS URL whose host matches the configured Genius origin is
  fetched. This prevents a compromised search response from turning Lyro into an
  arbitrary-host client.
- The page request carries `Accept`, `Accept-Language` and a descriptive
  `User-Agent`, but **no** `Authorization` header.
- The HTTP client has an explicit timeout (15 seconds by default) and the caller's
  context is propagated.
- The response body is bounded to 4 MiB and always closed.
- Non-2xx status is classified before parsing.
- Extracted text is passed through the presentation-layer sanitizer, which drops
  terminal control characters before printing.

### Limitations

- Lyro reads Genius's public HTML, which is not a versioned API. Markup changes
  can break extraction; the parser is covered by fixture-based tests.
- Genius can rate-limit or block automated page requests. Lyro does not retry,
  rotate clients or bypass access controls.
- Extraction returns plain text, not timing information, so synchronized lyrics
  remain out of scope for Phase 1.
- Users are responsible for complying with Genius's terms and applicable
  copyright law.

## Lyrics providers

`application.LyricsProvider` is a single coarse method:

```go
Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error)
```

The method intentionally hides provider-specific song search, result matching and
retrieval, so provider identifiers (for example a Genius song ID) never reach the
application layer. Implementations must return an error wrapping
`domain.ErrLyricsNotFound` when no lyrics are available, and the lookup use case
rejects blank lyrics text regardless of the returned error. The Genius adapter
described above is the implementation used by the CLI.

See `docs/decisions/0002-lookup-and-youtube-metadata.md` for the lookup and
metadata rationale, `docs/decisions/0003-genius-search-and-matching.md` for the
Genius search and matching decision,
`docs/decisions/0005-yt-dlp-metadata-extraction.md` for the decision to replace
the YouTube Data API, `docs/decisions/0006-yt-dlp-go-metadata-library.md` for the
decision to replace the external `yt-dlp` process with `yt-dlp-go`, and
`docs/decisions/0007-genius-lyrics-retrieval.md` for the lyrics retrieval
decision.
