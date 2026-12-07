---
name: genius-integration
description: Use when searching Genius for a song, matching Genius results against YouTube metadata, or designing a permitted lyrics retrieval integration.
---

# Genius Integration

## Purpose

Find the Genius song result that best matches metadata resolved from the submitted YouTube URL, then obtain lyrics only through a method permitted by the relevant provider terms and applicable rights.

## Important Capability Boundary

Do not assume the Genius public API returns the complete lyrics text. The API is useful for song search and metadata, but full-lyrics retrieval is a separate technical and policy concern.

Before implementing lyrics retrieval:
- Verify current official Genius API documentation.
- Confirm what the API response actually contains.
- Review applicable Genius terms and any third-party provider terms.
- Do not bypass access controls, paywalls, anti-bot protections, or technical restrictions.
- Do not scrape or redistribute full lyrics unless the method and use are permitted.
- If no permitted lyrics source is available, report that limitation clearly rather than pretending the search endpoint returned lyrics.

## Search Input

Build a search query from the best available metadata:
- Song title.
- Artist name, when confidently known.
- Optionally, cleaned title text when the video title contains suffixes such as `Official Video`, `Lyrics`, or `Visualizer`.

Do not blindly treat the YouTube channel name as the artist.

Keep title normalization conservative. Preserve meaningful words and avoid removing text that could distinguish a remix, live version, cover, or collaboration.

## Matching Results

Do not automatically select the first search result.

Evaluate available metadata such as:
- Normalized title similarity.
- Artist-name similarity.
- Featured artists.
- Version indicators (live, acoustic, remix, sped-up, slowed, cover).
- Album or release metadata when available.

Prefer a deterministic, explainable matching strategy. If confidence is low or multiple results are close, return an ambiguity result rather than silently selecting an incorrect song.

Keep matching logic independent of the Genius HTTP client so it can be tested without network access.

## Provider Client

- Keep Genius-specific request and response structures inside the infrastructure adapter.
- Keep access tokens in environment-based configuration.
- Use request contexts and explicit timeouts.
- Check status codes and decode errors explicitly.
- Respect API rate limits and provider terms.
- Do not log tokens.
- Map provider data into internal domain types; do not leak raw provider JSON into the application layer.

## Lyrics Retrieval Contract

Model song discovery and lyrics retrieval as distinct operations. A search result may contain a song URL and metadata without containing lyrics.

Use an explicit result type or error for:
- No search results.
- Ambiguous match.
- Song matched but lyrics unavailable.
- Provider rate limit.
- Authentication or permission failure.
- Temporary provider failure.

Do not return an empty lyrics string as if it were a successful lookup.

## Testing

Test:
- Search query construction.
- Empty search results.
- One clear match.
- Incorrect first result with a better later match.
- Different artists with similar titles.
- Live/remix/cover version mismatches.
- Ambiguous results.
- Provider errors and malformed responses.
- Lyrics unavailable through the configured permitted source.

Use fixtures and `httptest`; tests must not depend on live Genius credentials.
