# ADR 0005: yt-dlp Metadata Extraction

- Status: Superseded by ADR 0006 (metadata transport)
- Date: 2026-12-07
- Deciders: Lyro project owner

> ADR 0006 replaces the external `yt-dlp` process with the `yt-dlp-go` library.
> The rationale for avoiding the YouTube Data API and the provider port remain
> valid; the process invocation, environment filtering and stderr-based error
> taxonomy described below are historical.

## Context

ADR 0002 introduced a YouTube metadata adapter backed by the YouTube Data API
v3, and ADR 0004 wired it into the CLI. That design required a
`YOUTUBE_API_KEY`, a Google Cloud project and a shared API quota.

The original Flutter implementation did not use the YouTube Data API. It used
`play-dl` to validate URLs and read video metadata directly. The Go rewrite must
preserve that product expectation: Lyro should resolve a YouTube or YouTube
Music URL without requiring Google API credentials.

The existing boundaries remain valid:

- `domain.Song` is the normalized result.
- `application.MetadataProvider` is the provider port.
- `ResolveService` validates the URL before calling the provider.
- The CLI depends on the application abstraction, not infrastructure.

## Decision

Replace the YouTube Data API adapter with an external `yt-dlp` process behind
the unchanged `application.MetadataProvider` port.

### Runtime dependency

`yt-dlp` is an external executable, not a Go module. It must be installed and
available on `PATH`. There is no pinned version because extraction changes with
YouTube; users must keep the tool current. The adapter depends on
`--dump-single-json`, `--ignore-config`, `--no-playlist` and `--no-warnings`.

### Invocation

```text
yt-dlp --ignore-config --no-playlist --no-warnings --dump-single-json --
       https://www.youtube.com/watch?v=<video-id>
```

- The video ID comes from `domain.ParseVideoURL`; the canonical watch URL is
  rebuilt with `net/url`.
- The original user URL, including playlist and tracking parameters, is never
  passed to the child.
- The executable and arguments are separate argv entries. No shell is used.
- `--ignore-config` prevents user or system configuration from changing the
  invocation.
- The child receives a minimal environment. Application secrets such as
  `GENIUS_TOKEN` are withheld.
- Stdin is nil, so the child cannot read the terminal.

### Metadata mapping

| yt-dlp field | Domain field | Rule |
| --- | --- | --- |
| `id` | `Song.VideoID` | Must equal the requested ID. |
| `title` | `Song.Title` | Trimmed; must be non-blank. |
| `channel` | `Song.Channel` | Trimmed; fall back to `uploader` when empty. |
| `duration` | `Song.Duration` | Seconds; must be present and non-negative. |
| `artist`, `album` | `Song.Artist`, `Song.Album` | Intentionally empty. |

A video's channel is still not treated as the performing artist.

### Process reliability

- `exec.CommandContext` applies the caller's cancellation.
- The provider wraps it with a 30-second timeout.
- `WaitDelay` bounds inherited pipe draining.
- Stdout is capped at 8 MiB; one extra byte is captured so an oversized payload
  is detectable. Stderr is capped at 64 KiB.
- Capture writers discard overflow instead of returning an error, preventing the
  child from blocking on a full pipe.
- Child stdout and stderr are never logged or echoed.

### Error taxonomy

| Error | Meaning |
| --- | --- |
| `domain.ErrInvalidVideoID` | The ID is empty; no process is started. |
| `ErrExecutableNotFound` | `yt-dlp` is missing; wraps `exec.ErrNotFound` or `fs.ErrNotExist`. |
| `ErrExtractionFailed` | The process failed, including `WaitDelay` expiry. |
| `ErrInvalidResponse` | Invalid JSON, oversized output, mismatched ID, blank title, or missing/invalid duration. |
| `context.Canceled` / `context.DeadlineExceeded` | Preserved directly so the CLI can report cancellation or timeout. |

`yt-dlp` has no stable machine-readable error channel, so stderr text is not
mapped to `domain.ErrSongNotFound`. A video-unavailable, private or geo-blocked
failure surfaces as `ErrExtractionFailed` rather than being misclassified.

## Consequences

- Lyro no longer reads `YOUTUBE_API_KEY` and does not require a Google Cloud
  project or quota.
- Genius remains independent and still requires `GENIUS_TOKEN`.
- The domain, application ports and CLI contracts are unchanged.
- No Go dependency is added; `go.mod` is unchanged.
- Metadata extraction now depends on an external tool and network access.
- Extraction can break when YouTube changes. Users must update `yt-dlp`.
- Each lookup incurs process startup latency.
- Live or upcoming streams with a null duration are rejected as invalid
  metadata instead of being displayed as `0:00`.
- Tests inject a fake command runner and do not require `yt-dlp` or network
  access.

## Supersedes

This ADR supersedes the YouTube Data API transport described in ADR 0002 and the
`YOUTUBE_API_KEY` composition-root section of ADR 0004. The ports, domain
models, URL validation and use-case ordering from those ADRs remain in effect.

## Verification

- `internal/infrastructure/youtube/metadata_test.go` covers successful
  extraction, exact argv, channel fallback, empty IDs, both missing-executable
  error shapes, non-zero exit, `WaitDelay` expiry, malformed JSON, missing and
  invalid fields, cancellation, timeout, oversized output, environment
  filtering and error redaction.
- `cmd/lyro/main_test.go` proves resolver construction succeeds with no YouTube
  API key and ignores a legacy key.
- `internal/cli/cli_test.go` covers the updated help text and control-character
  sanitization.
- No test requires `yt-dlp` or network access.
