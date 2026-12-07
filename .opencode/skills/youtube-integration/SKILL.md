---
name: youtube-integration
description: Use when parsing YouTube or YouTube Music URLs, extracting video IDs, or resolving video metadata for Lyro.
---

# YouTube Integration

## Purpose

Convert a supported YouTube URL into a stable video identifier and retrieve the metadata needed to search for the corresponding song.

## Scope

Phase 1 uses YouTube as the source of the submitted video URL and metadata. It does not download or play audio.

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

Keep URL parsing as a pure function with table-driven tests. Do not mix URL parsing with HTTP requests.

## Metadata Resolution

- Use an official, permitted metadata source where possible.
- Keep provider-specific HTTP and JSON handling in the infrastructure layer.
- Map provider response fields into an internal song/video metadata model.
- Treat fields such as artist, album, and duration as optional unless the provider reliably supplies them.
- Do not assume the YouTube channel name is the artist name.
- Preserve the original submitted URL for diagnostics or display when appropriate, but avoid logging sensitive query data unnecessarily.

## HTTP Reliability

- Use request contexts and explicit timeouts.
- Check HTTP status codes before decoding successful response bodies.
- Limit response-body size.
- Handle malformed JSON and missing expected fields.
- Respect quotas, rate limits, and `Retry-After` when provided.
- Do not retry invalid requests, authentication failures, or other permanent errors.
- Avoid logging API keys or complete credential-bearing URLs.

## API and Policy Verification

Before implementing or changing the metadata integration:
1. Verify current official provider documentation.
2. Confirm required API credentials and enabled API products.
3. Confirm quota and rate-limit behaviour.
4. Confirm which metadata fields are actually available.
5. Record material limitations in `docs/API.md`.

Do not claim that a YouTube Music URL automatically provides artist or album metadata. The URL primarily identifies a video; metadata quality depends on the chosen provider.

## Testing

Use table-driven unit tests for URL parsing, including:
- Standard watch URL.
- Music subdomain URL.
- Short URL.
- Missing ID.
- Empty input.
- Malformed URL.
- Unsupported host.
- Similar-looking malicious host.
- Extra query parameters and fragments.

Use `httptest.Server` for metadata client tests:
- Successful response.
- Non-2xx response.
- Invalid JSON.
- Missing video.
- Timeout or cancellation.
- Oversized response body.

Do not require real API credentials in unit or CI tests.
