# ADR 0004: CLI Metadata Resolution

- Status: Amended by ADR 0005 (credentials and composition)
- Date: 2026-12-07
- Deciders: Lyro project owner

> ADR 0005 removed `YOUTUBE_API_KEY` and replaced the YouTube Data API adapter
> with `yt-dlp`; ADR 0006 replaced that process with the `yt-dlp-go` library.
> The CLI contracts, output format and error mapping in this ADR remain
> authoritative except where noted below. ADR 0007 superseded the
> metadata-only scope: the CLI now uses `LookupService` and prints lyrics after
> the metadata block.

## Context

ADR 0001 defined URL validation and ADR 0002 defined the metadata and lookup
ports, including the YouTube metadata adapter (now `yt-dlp-go`; see ADR 0006).
`LookupService` orders
metadata resolution before lyrics retrieval, but no lyrics provider exists, so
the end-to-end lookup use case cannot succeed yet.

The current milestone is narrower: accept a YouTube or YouTube Music URL,
resolve its video metadata, and print the available song fields. Lyrics lookup,
the interactive TUI and playback stay out of scope. The CLI still must not
contain business logic, and infrastructure must not be constructed by the
presentation layer.

A second constraint is testability. Tests must never perform a live API request
or require a real credential, and missing configuration must not hide a URL or
argument error.

## Decision

### Metadata-only use case

`internal/application/resolve.go` adds `ResolveService`:

```go
func NewResolveService(metadata MetadataProvider) (*ResolveService, error)
func (s *ResolveService) Resolve(ctx context.Context, rawURL string) (domain.Song, error)
```

`NewResolveService` rejects a nil metadata provider at construction.
`Resolve` parses the URL and then calls `MetadataProvider.Song` exactly once.
It returns a zero `domain.Song` on failure, wraps causes with `%w`, uses
lowercase contextual messages, propagates `ctx` unchanged, and never includes
the raw URL.

The shared parse-then-fetch logic is an unexported `resolveMetadata` helper used
by both `ResolveService.Resolve` and `LookupService.Lookup`. The ordering and
validation rules therefore exist in one place. Each use case adds its own
lowercase prefix: `resolve song:` or `lookup song:`. `LookupService` keeps its
existing lyrics stage, blank-lyrics check and `errors.Is` semantics.

### Injected resolver factory

The CLI defines two exported contracts in `internal/cli`:

```go
type SongResolver interface {
    Resolve(ctx context.Context, rawURL string) (domain.Song, error)
}

type ResolverFactory func() (SongResolver, error)
```

`Run` and `NewRootCommand` accept a `ResolverFactory`. The command validates
Cobra arguments and the URL shape before calling the factory. This ordering is
deliberate: an invalid URL remains exit code 2 even when the metadata provider
cannot reach YouTube.
The factory is also what makes CLI tests network-free — a fake returns
a fake `SongResolver`.

A nil factory, a factory error, or a factory that returns a nil resolver is a
runtime failure (exit 1), not a usage error.

### Composition root

Infrastructure composition lives in `cmd/lyro/main.go`, not in `internal/cli`:

1. Construct `youtube.NewMetadataProvider()`.
2. Construct `application.NewResolveService(provider)`.
3. Pass the factory to `cli.Run`.

The provider is constructed lazily, only after URL validation. No credential is
read. A provider failure is reported at resolution time, so it cannot mask a URL
or argument error. No dotenv dependency is introduced.

### Output contract

On success the command prints one field per line, in this order:

```text
Title: ...
Artist: ...      # only when non-empty
Album: ...       # only when non-empty
Channel: ...     # only when non-empty
Duration: 3:33
Video ID: dQw4w9WgXcQ
```

Optional fields are omitted when their trimmed value is empty. Durations render
as `m:ss` under an hour and `h:mm:ss` at or over an hour; zero is `0:00` and
sub-second precision is truncated. Raw URLs and provider payloads are never
printed.

### Errors and exit codes

| Condition | Behaviour | Exit code |
| --- | --- | --- |
| Invalid arguments, unknown flags, invalid URL shape | Usage error with a hint to run `lyro --help` | 2 |
| Invalid `LYRO_LOG_LEVEL` | Usage error; resolver factory is never called | 2 |
| Missing configuration (factory error) | `resolve song: ...` runtime error | 1 |
| `domain.ErrSongNotFound` | `no song found for that video` | 1 |
| `context.Canceled` | `song resolution canceled` | 1 |
| `context.DeadlineExceeded` | `song resolution timed out` | 1 |
| Other provider errors | Pass through; adapters already emit safe lowercase messages | 1 |

Operational logging records `song resolved` with only `video_id`. The raw URL,
tracking parameters, titles and credentials are never logged.

## Consequences

- Metadata resolution is usable today without waiting for a lyrics provider.
- The CLI is testable without a network or credential, and configuration
  failures cannot mask usage errors.
- `ResolveService` and `LookupService` share one URL-validation ordering, so
  future changes cannot make them diverge silently.
- `Artist` and `Album` will usually be absent because the YouTube player
  response does not reliably identify them. Consumers must handle that.
- Wiring lyrics later adds a provider adapter and one factory dependency; the
  CLI contract and output format may then gain a lyrics view or TUI.

## Deferred

- Lyrics retrieval and the `LyricsProvider` adapter.
- Bubble Tea TUI, scrolling, clipboard support.
- Playback, queues, playlists, seeking, volume and synchronized lyrics.

## Verification

- `internal/application/resolve_test.go` covers the success path, exact video ID
  passed to the provider, invalid URLs skipping the provider, provider errors,
  zero-value results on failure, nil dependencies, context propagation,
  cancellation, and absence of URL leakage.
- `internal/cli/cli_test.go` replaces the old video-ID-only expectations with
  metadata output, optional fields, duration formatting, factory and resolver
  failures, `ErrSongNotFound`, cancellation, deadline, exit codes, factory-call
  ordering, context propagation, help text and log redaction.
- `cmd/lyro/main_test.go` covers resolver construction without a YouTube API key
  and with a legacy key present, without network access.
- `go test ./...`, `go vet ./...`, `go build ./...` and `golangci-lint run`
  remain the quality gates.
