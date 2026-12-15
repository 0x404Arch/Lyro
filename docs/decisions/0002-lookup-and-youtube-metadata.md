# ADR 0002: Lookup Use Case and YouTube Metadata Provider

- Status: Superseded in part by ADR 0005 and ADR 0006 (metadata transport)
- Date: 2026-12-07
- Deciders: Lyro project owner

> ADR 0005 replaced the YouTube Data API adapter described here with the
> external `yt-dlp` executable and removed `YOUTUBE_API_KEY`; ADR 0006 replaced
> that process with the `yt-dlp-go` library. The domain models, ports and
> use-case ordering in this ADR remain authoritative.

## Context

Phase 1 must turn a YouTube or YouTube Music URL into a song and its lyrics.
ADR 0001 established that URL validation is a domain rule and produces a
`domain.VideoID` without network I/O. This ADR covers the next layer: resolving
metadata, defining the ports that lyrics retrieval will satisfy, and
implementing the first real provider against the YouTube Data API v3.

The constraints are that the domain must not depend on infrastructure, the CLI
must not contain business logic, provider failures must be distinguishable, and
no secret may leak through errors or logs. There is also no lyrics provider yet,
so the design must allow the lyrics milestone to land without changing the
application contract.

## Decision

### Layering

| Package | Responsibility |
| --- | --- |
| `internal/domain` | `VideoID`, `Song`, `Lyrics` and domain sentinels. No I/O. |
| `internal/application` | `MetadataProvider` and `LyricsProvider` ports, `LookupResult`, `LookupService`. Depends only on `domain`. |
| `internal/infrastructure/youtube` | YouTube Data API v3 adapter. Implements `application.MetadataProvider`. |

The dependency direction is `infrastructure → application → domain`. The CLI is
deliberately not wired to `LookupService` yet: there is no lyrics provider, so
the end-to-end use case cannot succeed. Wiring is deferred to the milestone that
adds one.

### Domain models

`Song` holds the normalized identity of a song: `VideoID`, `Title`, `Artist`,
`Album`, `Channel` and `Duration`. It is deliberately provider-agnostic so a
future lyrics or playback adapter never learns about YouTube response shapes.
`Lyrics` holds `Text` and `Source`.

`Artist` and `Album` exist but the YouTube adapter leaves them empty. The API
does not reliably provide either, and a video's channel title is not always the
performing artist. Mapping `snippet.channelTitle` into `Artist` would produce
confidently wrong data, so it maps to `Channel` instead and the limitation is
documented on the type.

### Ports

`MetadataProvider.Song(ctx, VideoID)` is narrow and provider-neutral.

`LyricsProvider` has a single method, `Lyrics(ctx, Song)`. The alternative
design — separate `Search` and `Fetch` methods parameterized by a
provider-specific ID — would push Genius-style search, candidate ranking and
matching heuristics into the application layer. That leaks a vendor model and
makes the use case depend on scoring rules that belong to the provider.

Trade-off: the coarse port means the application layer cannot observe or tune
search and fetch separately, and the adapter owns all matching heuristics. If a
second lyrics provider ever needs a different strategy, the port stays stable
and only adapters change. Observability can be added with adapter-level logging
instead of widening the port.

### Use case

`LookupService.Lookup` orders operations strictly:

1. Parse the URL with `domain.ParseVideoURL`. Invalid input fails before any
   provider is called.
2. Resolve metadata.
3. Retrieve lyrics with the resolved song, so adapters can use the title,
   channel and duration for matching.
4. Reject blank lyrics text with `domain.ErrLyricsNotFound`. A provider that
   returns no error and emptiness is treated as a failure, never as success.

Each stage wraps its cause with `%w` and lowercase context, and the raw URL is
never part of an error. `NewLookupService` rejects nil dependencies so a missing
provider fails at construction, not at first use.

### YouTube adapter

`NewMetadataProvider(apiKey, client)` trims and validates the key, applies a
10-second default timeout when the caller passes no client, and targets
`https://youtube.googleapis.com/youtube/v3/videos`. Request construction uses
`net/url`, so the key, ID and `part` values are properly escaped.

Response handling:

- Non-2xx status is classified before decoding, using status code plus the
  `error.errors[].reason` field for 403 responses.
- Bodies are bounded to 1 MiB with `io.LimitReader`.
- Exactly one item is required. Zero items map to `domain.ErrSongNotFound`
  because the API reports an unavailable video as an empty array, not an error.
- The returned item ID must equal the requested ID; the title must be non-blank;
  the duration must parse. Anything else is `ErrInvalidResponse`.
- The duration parser implements only `P[nD][T[nH][nM][nS]]`, with ordered,
  unique, uppercase designators and explicit overflow checks. No dependency is
  added for a format this small.

### Error taxonomy

| Error | Meaning |
| --- | --- |
| `domain.ErrSongNotFound` | The provider conclusively has no such song. |
| `domain.ErrLyricsNotFound` | No lyrics are available, or the lyrics text is blank. |
| `ErrMissingAPIKey` | The provider was constructed without a key. |
| `ErrRequestFailed` | Transport failure or provider-side error. |
| `ErrRateLimited` | Quota exhaustion or throttling. |
| `ErrUnauthorized` | The API key was rejected. |
| `ErrInvalidResponse` | The response is malformed, ambiguous or too large. |

Sentinels are exported because callers need to branch and tests need to assert
without matching strings. Domain sentinels stay in `domain` so the application
layer's `errors.Is` checks work for every adapter.

### Secrets

The API key travels in the query string, so `*url.Error` would leak it. The
adapter unwraps `*url.Error` and reports only the inner cause, keeps the request
URL out of every message, and never echoes response bodies. Context
cancellation is preserved by wrapping with `%w`, so
`errors.Is(err, context.Canceled)` still holds.

## Consequences

- The lyrics milestone adds an adapter plus one line of wiring, with no changes
  to the ports or the use case.
- Artist and album may remain empty for the whole of Phase 1. Consumers must
  handle that; the TUI may show the channel instead.
- Blank lyrics are a failure by construction, which prevents the UI from
  rendering an empty lyrics view.
- The strict duration parser rejects ISO 8601 forms YouTube does not emit. If
  that ever changes, the parser is local and testable.
- Rejecting oversized bodies converts a potential memory spike into a normal
  `ErrInvalidResponse`.
- The application package cannot distinguish "search failed" from "matching
  failed" for lyrics. That is accepted in exchange for not leaking a vendor
  model; adapters log those stages themselves.

## Verification

- `internal/application/lookup_test.go` covers the success path, exact provider
  inputs, URL validation before provider calls, metadata short-circuiting,
  lyrics failure, blank lyrics, nil dependencies, context propagation,
  cancellation and absence of URL leakage.
- `internal/infrastructure/youtube/metadata_test.go` covers constructor
  validation, request shape and query parameters, field mapping, trimming, an
  empty ID that never reaches the network, every classification branch, the
  1 MiB bound, context cancellation, transport failures, and the guarantee that
  errors never contain the API key. A table-driven test covers the ISO 8601
  parser, including accepted examples and malformed, ordering and overflow
  cases.
- No test uses a live API or a real credential; all HTTP is served by
  `httptest`.
