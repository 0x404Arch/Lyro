---
name: go-testing
description: Use when writing, running, or reviewing automated tests for Lyro's Go code, including URL parsing, provider clients, application use cases, and CLI behaviour.
---

# Go Testing

## Purpose

Keep Lyro's core workflow reliable through fast, deterministic tests.

## Testing Strategy

Use the standard Go `testing` package by default. Add a third-party testing library only when it provides clear value.

Prioritize tests in this order:
1. Pure unit tests for URL parsing, normalization, and song matching.
2. Application tests using fake provider implementations.
3. Provider adapter tests using fake clients.
4. HTTP adapter tests using `httptest.Server`.
5. CLI command tests for argument validation and output behaviour.
6. A small number of opt-in integration tests for live external APIs, if genuinely needed.

## Test Design

- Use table-driven tests for input variants and edge cases.
- Keep tests deterministic and independent of network access.
- Name tests by behaviour, not implementation detail.
- Test public package behaviour rather than private implementation details wherever practical.
- Use `t.Parallel()` only when tests do not share mutable state or interfere with environment variables.
- Use `t.TempDir()` for temporary files.
- Clean up test servers and resources with `t.Cleanup()` or `defer`.
- Avoid sleeps; use controlled channels or test servers for timing behaviour.

## Essential Lyro Test Cases

### URL Parsing
- Valid `youtube.com/watch?v=...`.
- Valid `music.youtube.com/watch?v=...`.
- Valid `youtu.be/...`.
- Missing or empty video ID.
- Invalid URL.
- Unsupported or deceptive host.
- Extra query parameters.
- Empty input.

### Metadata Resolution (yt-dlp-go)
- Successful resolution with a fake video client.
- Only the validated video ID is passed to the client.
- Metadata-only fallback when the library returns a video with a format error.
- Empty video ID, with no client call.
- Missing, blank or mismatched video ID.
- Missing title.
- Missing or non-positive duration.
- Playability, HTTP and invalid-ID error mapping.
- HTTP errors take precedence over playability errors in a joined error.
- Timeout and context cancellation.
- Errors never contain the video ID or a raw URL.

### Genius Search and Matching
- No result.
- Exact title and artist match.
- Similar title, different artist.
- Multiple close matches.
- Live/remix/cover mismatch.
- Missing artist metadata.
- Provider error and malformed response.

### Application Use Case
- Full successful flow.
- URL validation fails before network access.
- Metadata provider fails.
- Genius search fails.
- No matching song.
- Ambiguous song match.
- Song found but permitted lyrics retrieval is unavailable.
- Context cancellation.

### CLI
- Missing argument.
- Invalid URL.
- Successful lyrics output.
- Useful error printed to stderr.
- Non-zero exit code for failure.

## HTTP Tests

Use `httptest.NewServer` to simulate HTTP provider endpoints. Assert:
- HTTP method and path.
- Required query parameters and headers.
- Correct handling of status codes.
- Response decoding and validation.
- Request cancellation and timeout behaviour where practical.

The YouTube metadata adapter uses the `yt-dlp-go` library, not `httptest`;
inject a fake video client instead.

Never make ordinary unit tests call real YouTube, the `yt-dlp-go` library, or
Genius endpoints. Use a fake video client for metadata resolution.

## Commands

Run targeted tests while developing:

```bash
go test ./internal/...
```

Run the complete suite:

```bash
go test ./...
```

Run race detection:

```bash
go test -race ./...
```

Run static checks:

```bash
go vet ./...
```

Format changed files:

```bash
gofmt -w .
```

Only report commands that were actually executed and their real results.

## Test Quality

A test should fail when the behaviour is broken. Avoid tests that merely execute code without asserting meaningful outcomes. Prefer clear failure messages that show expected and actual values.
