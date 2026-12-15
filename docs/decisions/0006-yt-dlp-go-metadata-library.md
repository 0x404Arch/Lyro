# ADR 0006: YouTube Metadata via the yt-dlp-go Library

- Status: Accepted
- Date: 2026-12-15
- Supersedes: ADR 0005 (metadata transport)
- Deciders: Lyro project owner

## Context

ADR 0005 replaced the YouTube Data API with the external `yt-dlp` executable so
Lyro would not need a Google API key or quota. That decision worked, but it made
metadata resolution depend on a Python tool that every user had to install, and
it forced Lyro to manage a child process: argv, timeout, pipe bounds, a scrubbed
environment and stderr classification.

`github.com/0x404Arch/yt-dlp-go` now provides the same metadata through a Go
module. It is standard-library-only, talks to YouTube's InnerTube `/player`
endpoint with first-party client profiles, and returns typed metadata. Lyro can
remove the process boundary without changing the `application.MetadataProvider`
port or the `domain.Song` model.

The constraints remain:

- No YouTube Data API key and no Google Cloud project.
- Domain and application layers must not depend on the provider.
- No secret, raw URL or provider payload in errors or logs.
- Unit tests must not require network access.

## Decision

Replace the `os/exec` adapter with `github.com/0x404Arch/yt-dlp-go` behind the
unchanged `application.MetadataProvider` port.

### Dependency

The module is pinned in `go.mod` (`v0.1.0` at the time of this decision). It is
MIT licensed and imports only the Go standard library. Lyro does not shell out
to `yt-dlp` and does not require Python.

### Invocation

The adapter passes the video ID produced by `domain.ParseVideoURL` to
`Client.GetVideo`. The raw user URL is never forwarded, so playlist and tracking
parameters never reach the provider. The library accepts either an ID or a URL;
Lyro deliberately uses the ID because it has already been validated.

`NewMetadataProvider` injects an `http.Client` with a 30-second timeout. The
provider also wraps the caller's context with the same 30-second budget, so
cancellation and deadlines propagate.

### Metadata mapping

| Library field | Domain field | Rule |
| --- | --- | --- |
| `Video.ID` | `Song.VideoID` | Must equal the requested ID. |
| `Video.Title` | `Song.Title` | Trimmed; must be non-blank. |
| `Video.Author` | `Song.Channel` | Trimmed; the channel author, not necessarily the artist. |
| `Video.Duration` | `Song.Duration` | `time.Duration`; must be positive. |
| — | `Song.Artist` | Intentionally empty; not reliably identified. |
| — | `Song.Album` | Intentionally empty; not available. |

### Metadata-only fallback

`GetVideo` returns a usable `*Video` together with a non-nil error when no client
yielded downloadable formats. Phase 1 only needs metadata, so the adapter
accepts a fallback whose ID, title and duration validate. If the fallback is
invalid, the response is rejected with `ErrInvalidResponse`.

This is a deliberate difference from a generic library consumer: Lyro does not
care whether the video is downloadable, only whether the metadata is sound.

### Error taxonomy

| Condition | Provider error | Notes |
| --- | --- | --- |
| Empty video ID | `domain.ErrInvalidVideoID` | No request is made. |
| `ytdlp.ErrInvalidVideoID` | `domain.ErrInvalidVideoID` | The ID was rejected by the library. |
| `*ytdlp.PlayabilityError` | `domain.ErrVideoUnavailable` | Private, age-restricted, region-locked or bot check. |
| `*ytdlp.HTTPError` | `ErrRequestFailed` | Transport or unexpected HTTP status. |
| `ytdlp.ErrNoFormats`, `ytdlp.ErrCiphered`, other failures | `ErrRequestFailed` | No usable response and no valid fallback. |
| Invalid ID, blank title, non-positive duration, empty response | `ErrInvalidResponse` | The response cannot be trusted as one song. |
| `context.Canceled`, `context.DeadlineExceeded` | Preserved | Callers can branch with `errors.Is`. |

HTTP failures are checked before playability failures because a joined error can
contain both, and a rejected request is not conclusive evidence that the video
is unavailable.

### Phase boundary

The library also supports format selection and downloads. Lyro does not use
those capabilities in Phase 1. Playback, streaming and download code remain out
of scope (AGENTS.md §9).

## Consequences

- Users no longer install `yt-dlp` or Python; `go build` is sufficient.
- The process-management code, the environment allowlist, the bounded buffers
  and the stderr classification are deleted.
- `go.mod` gains one direct dependency. The unused viper, bubbletea, lipgloss
  and bubbles entries were removed by `go mod tidy`; the TUI libraries must be
  re-added as direct requires when the TUI milestone starts.
- The library is an unofficial, reverse-engineered InnerTube client. Client
  versions go stale and YouTube may require new tokens; upgrades are a
  maintenance task, not a one-time integration.
- Metadata still lacks a reliable performing artist and album. The Genius
  matcher remains title-only for most inputs, and its strict ambiguity rules
  still apply.
- The library's `PlayabilityError` gives Lyro a typed unavailable state that the
  old stderr-based adapter could not provide. The CLI now reports a dedicated
  message instead of a generic extraction failure.
- Tests inject a fake video client and require no network access.

## Supersedes

This ADR supersedes ADR 0005's transport decision. The `application` port,
domain model, URL validation and CLI contracts from ADR 0001, 0002 and 0004
remain in effect. ADR 0005's reasoning about not requiring a Google API key
still applies.

## Verification

- `internal/infrastructure/youtube/metadata_test.go` covers constructor
  defaults, field mapping, ID preservation, the metadata-only fallback, empty
  IDs that never reach the client, invalid responses, every error
  classification, precedence of HTTP errors over playability errors, canceled
  contexts, provider timeouts and absence of the video ID in errors.
- `cmd/lyro/main_test.go` still proves resolver construction does not require a
  YouTube API key.
- `go test ./...`, `go vet ./...`, `go test -race ./...` and `golangci-lint run`
  are the quality gates.
