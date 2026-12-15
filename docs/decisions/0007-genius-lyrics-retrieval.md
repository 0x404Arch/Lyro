# ADR 0007: Genius Lyrics Retrieval

- Status: Accepted
- Date: 2026-12-15
- Deciders: Lyro project owner

## Context

ADR 0002 defined a coarse `application.LyricsProvider` port and ADR 0003
implemented Genius search and matching, but deliberately left full lyrics out of
scope. The public Genius JSON API returns metadata only; it has no endpoint that
returns lyrics text. The project owner explicitly chose to combine the Genius
API for search/matching with reading the matched Genius song page for the
complete lyrics, and requires the output to be correct rather than partial.

That choice reverses the statement in ADR 0003 that Lyro does not read song
pages. It is recorded here rather than editing history.

The constraints stay the same:

- The domain must not depend on infrastructure, and the application layer must not
  learn about Genius IDs or HTML.
- The token must never leak through errors or logs.
- A compromised or unexpected search result must not turn the page fetcher into an
  arbitrary-host HTTP client.
- Tests must not use the network or a real credential.
- Phase 1 remains lyrics display only; no playback, timing or TUI work.

## Decision

### Placement

`internal/infrastructure/genius/lyrics.go` adds `LyricsProvider`, which composes
the existing `Client.Search` and pure `Match`:

| File | Responsibility |
| --- | --- |
| `lyrics.go` | Page URL validation, bounded fetch, status mapping, HTML lyrics extraction. |
| `lyrics_test.go` | Fixture-based extraction and provider tests using `httptest` only. |
| `client.go`, `query.go`, `match.go` | Unchanged search, query cleaning and matching. |

`LyricsProvider` implements ADR 0002's `application.LyricsProvider`:

```go
type LyricsProvider struct {
    search     *Client
    pageClient *http.Client
    baseURL    string
}

func NewLyricsProvider(search *Client, pageClient *http.Client) (*LyricsProvider, error)
func (p *LyricsProvider) Lyrics(ctx context.Context, song domain.Song) (domain.Lyrics, error)
```

`NewLyricsProvider` requires a non-nil search client and substitutes a 15-second
`http.Client` when none is supplied. `baseURL` defaults to `https://genius.com`
and is unexported so tests can point it at an `httptest` server.

`Lyrics` runs `Search → Match → fetch page → extract`. The provider owns all
Genius-specific concepts; the application receives only `domain.Lyrics{Text,
Source}`, with `Source` set to `"genius"`.

### Song page selection

The page URL is the `result.url` of the single candidate accepted by `Match`.
Lyro does not build page URLs from titles, follow links found in the page, or
send the user's YouTube URL anywhere. `songPageURL` accepts a URL only when:

- it parses and is absolute;
- it has no userinfo;
- its scheme and host match the configured base URL (case-insensitively).

Anything else fails with `ErrLyricsInvalidResponse` before a request is made.

### Token isolation

The Genius access token is needed only for `GET https://api.genius.com/search`.
The song page is a different origin, so the page request is built separately and
never carries `Authorization`. This is enforced in `fetchLyrics`, which sets only
`Accept`, `Accept-Language` and a descriptive `User-Agent`, and is asserted by a
test.

### HTML extraction

The page is parsed with `golang.org/x/net/html`. Lyrics come from the outermost
`div[data-lyrics-container="true"]` elements, falling back to the
`Lyrics__Container` styling class for older pages. Within each container:

- `<br>` always advances a line, so consecutive breaks preserve the blank lines
  between song sections.
- Block-level elements become line boundaries.
- `data-exclude-from-selection="true"` subtrees and the `LyricsHeader__Container`
  class are skipped, excluding contributor chrome such as "Read More".
- `script`, `style`, `noscript`, `template` and `svg` subtrees are skipped.
- Runs of Unicode whitespace in text nodes collapse to a single space. Leading
  whitespace is dropped at the start of a line and trailing spaces are trimmed at
  line ends, so source indentation does not reach the output while inline
  elements stay separated.
- Consecutive blank lines collapse, and leading/trailing whitespace is removed.
- Non-empty containers are joined with one blank line.

`lyrics_state` is metadata only and is not treated as proof that the page yields
lyrics. A page with no usable container returns an error wrapping both
`ErrLyricsUnavailable` and `domain.ErrLyricsNotFound`.

### Error behaviour

| Condition | Error |
| --- | --- |
| Search or match failure | Existing search/match sentinel, wrapped. |
| No lyrics container or all containers empty | `ErrLyricsUnavailable` + `domain.ErrLyricsNotFound` |
| HTTP 401 or 403 | `ErrLyricsUnauthorized` |
| HTTP 429 | `ErrLyricsRateLimited` |
| HTTP 5xx or another non-2xx status | `ErrLyricsRequestFailed` |
| Transport failure | `ErrLyricsRequestFailed`, URL removed |
| Unexpected page URL, oversized body, unparseable HTML | `ErrLyricsInvalidResponse` |
| Context canceled or deadline exceeded | `context.Canceled` / `context.DeadlineExceeded` |

Errors never include the token, the song page URL or the page body. Outcome
errors wrap domain sentinels where applicable so the CLI can map them to friendly
messages.

### HTTP safeguards

- Explicit default timeout on the page client; caller context is propagated.
- Response body bounded to 4 MiB and closed on every path.
- Non-2xx classified before parsing.
- Host allow-list prevents arbitrary-host fetches.
- Transport errors unwrap `*url.Error` so the URL is not echoed.
- No retries, client rotation or access-control bypass.

### CLI contract

Genius search, matching and lyrics retrieval are wired into the existing
`LookupService`. The CLI's `SongLookup`/`LookupFactory` contracts now return
`application.LookupResult`. On success the command prints the metadata block,
then, when lyrics are non-empty, a `Source: genius` line, one blank line and the
lyrics text. Blank lyrics remain an error before output. Errors map to:

| Condition | Message |
| --- | --- |
| `domain.ErrAmbiguousSongMatch` | `multiple songs matched; refusing to guess` |
| `domain.ErrLyricsNotFound` | `no lyrics found for that song` |
| `domain.ErrSongNotFound` | `no song found for that video` |
| `context.Canceled` | `song lookup canceled` |
| `context.DeadlineExceeded` | `song lookup timed out` |

Extracted lyrics pass through `sanitizeLyrics`, which normalizes line endings,
turns tabs into spaces and drops C0, DEL and C1 control characters (including
`ESC`) so provider text cannot alter the terminal.

## Consequences

- Lyro now returns complete lyrics, not a preview. Search still uses the official
  API and matching heuristics; only the text comes from the page.
- The page reader depends on Genius HTML that is not a versioned contract. Parser
  tests use captured fixtures, and a markup change requires updating the fixture
  and parser together.
- Genius may rate-limit or block page requests. Lyro reports the failure and does
  not retry or bypass controls.
- The `golang.org/x/net` dependency is added for HTML parsing. It is pinned to
  preserve the project's Go directive.
- Token isolation is a hard invariant: any future change that reuses the API
  client for page requests would violate this ADR.
- Synchronized lyrics remain out of scope because the page yields plain text
  without timing.
- Users remain responsible for complying with Genius's terms and copyright law.

## Verification

- `TestLyricsProviderRetrievesLyrics` covers the end-to-end search, match and page
  path, asserts the page request carries no `Authorization`, and checks the
  extracted text.
- `TestExtractLyrics` and `TestExtractLyricsTable` cover fixtures for multiple
  containers, `<br>` blank lines, inline annotations, block elements, excluded
  chrome, skipped scripts/styles, entities and whitespace normalization.
- `TestLyricsProviderUnavailableLyrics`, `TestLyricsProviderStatusErrors`,
  `TestLyricsProviderBoundsPage`, `TestLyricsProviderRejectsUnexpectedPageURL`,
  `TestLyricsProviderCancelsPageRequest` and
  `TestLyricsProviderTransportErrorsDoNotLeakURL` cover failure and safety paths.
- CLI and composition-root tests use fakes; no test performs a live request or
  needs a real `GENIUS_TOKEN`.
- `gofmt`, `go vet ./...`, `go test ./...`, `go build ./...` and
  `golangci-lint run` remain the quality gates.
