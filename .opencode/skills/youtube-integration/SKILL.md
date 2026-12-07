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

YouTube metadata is extracted with the external `yt-dlp` executable. Lyro does
**not** use the YouTube Data API and must never require a `YOUTUBE_API_KEY` or a
Google Cloud project.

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
parsing with process execution or metadata parsing.

## Metadata Resolution with yt-dlp

- Treat `yt-dlp` as an untrusted external process boundary.
- Build a canonical watch URL from the already-validated video ID:
  `https://www.youtube.com/watch?v=<id>`. Never pass the original user URL,
  which may carry playlist or tracking parameters.
- Invoke the executable with an argument array. Never use a shell or string
  interpolation.

```text
yt-dlp --ignore-config --no-playlist --no-warnings --dump-single-json --
       https://www.youtube.com/watch?v=<id>
```

- Use `--ignore-config` so user or system configuration cannot inject
  behaviour.
- Use `--` before the URL.
- Leave stdin nil so the child cannot read the terminal.
- Pass a minimal environment that preserves `PATH`, home and temporary
  directories, locale, TLS certificate paths and proxy variables, but withholds
  application secrets such as `GENIUS_TOKEN`.
- Apply a provider timeout (30 seconds) and a short `WaitDelay` for inherited
  pipes.
- Bound captured stdout and stderr. Discard overflow rather than blocking the
  child; report oversized stdout as invalid metadata.
- Never log or echo child stdout or stderr.

Map the JSON fields into the internal model:

| yt-dlp field | Domain field | Rule |
| --- | --- | --- |
| `id` | `Song.VideoID` | Must equal the requested ID. |
| `title` | `Song.Title` | Trimmed; must be non-blank. |
| `channel` | `Song.Channel` | Trimmed; fall back to `uploader` when empty. |
| `duration` | `Song.Duration` | Seconds; must be present and non-negative. |
| `artist`, `album` | `Song.Artist`, `Song.Album` | Intentionally left empty. |

Do not assume the YouTube channel name is the artist name. Do not guess artist
or album metadata.

## Process Reliability

- Use `exec.CommandContext` and respect context cancellation.
- Classify context cancellation and deadlines explicitly. A killed child often
  reports a signal error, not a context error.
- Detect a missing executable through both `exec.ErrNotFound` and
  `fs.ErrNotExist`.
- Treat a non-zero exit or `WaitDelay` expiry as an extraction failure.
- Treat malformed JSON, a missing or mismatched ID, a blank title and a missing
  or invalid duration as invalid metadata.
- Do not map stderr text to `domain.ErrSongNotFound`. `yt-dlp` has no stable
  machine-readable error channel, and messages also cover geo-blocking and
  access failures.
- Do not retry permanent failures automatically.

## Dependency and Policy

`yt-dlp` is an external runtime dependency, not a Go module. Document that users
must install it and keep it current because YouTube extraction changes
frequently. Lyro reads metadata only; it does not download media or bypass
access restrictions.

- macOS: `brew install yt-dlp`
- Linux: `pipx install yt-dlp` or the distribution package
- Windows: `winget install yt-dlp`
- Updates: `yt-dlp -U` for standalone/pip installs, or the package manager

## Testing

Use a fake command runner. Never require `yt-dlp`, network access or real
credentials in ordinary unit tests.

Cover:

- Successful metadata extraction.
- Exact executable name and argument vector.
- Channel fallback to `uploader`.
- Invalid or empty video ID, with no process execution.
- Missing executable in both error shapes.
- Non-zero exit and `WaitDelay` expiry.
- Context cancellation and timeout.
- Invalid JSON.
- Missing, blank or mismatched ID.
- Missing title.
- Missing, negative or overflowing duration.
- Oversized output.
- Errors never contain the video ID, URL, stdout or stderr.
