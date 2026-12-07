# ADR 0001: YouTube URL Parsing

- Status: Accepted
- Date: 2026-12-07
- Deciders: Lyro project owner

## Context

Lyro's Phase 1 flow starts with a YouTube or YouTube Music URL. The application
needs one tested, pure function that validates the URL and extracts a stable
video ID before any metadata request is made.

The parser must not perform network I/O. It must also avoid leaking tracking
parameters or credentials through errors, and it must reject deceptive hosts
rather than relying on substring matching.

The repository previously contained no Go implementation, so this ADR defines
the first domain contract.

## Decision

URL parsing lives in `internal/domain` because accepting a URL form is a product
rule, not an HTTP detail. The parser uses only the standard library.

### Supported URLs

| Form | Supported |
| --- | --- |
| `http(s)://youtube.com/watch?v=ID` | Yes |
| `http(s)://www.youtube.com/watch?v=ID` | Yes |
| `http(s)://m.youtube.com/watch?v=ID` | Yes |
| `http(s)://music.youtube.com/watch?v=ID` | Yes |
| `http(s)://youtu.be/ID` | Yes |
| `http(s)://youtube.com/shorts/ID` | Yes |
| `http(s)://www.youtube.com/shorts/ID` | Yes |
| `http(s)://m.youtube.com/shorts/ID` | Yes |
| `youtube.com/embed/ID` | No |
| `youtube.com/live/ID` | No |
| `youtube-nocookie.com/embed/ID` | No |
| Playlist-only URLs | No |
| Bare video IDs | No |
| Scheme-less URLs | No |

`music.youtube.com` supports `/watch` only. The short-link host supports exactly
one path segment. Query parameters other than `v` are ignored, including `list`,
`index`, `si`, `t`, `feature`, and `utm_*`.

### Video ID predicate

A video ID is accepted when:

- its length is between 11 and 64 bytes, and
- every byte is in `[A-Za-z0-9_-]`.

IDs are case-sensitive. YouTube does not officially document an 11-character
guarantee, so the parser keeps an 11-byte minimum based on observed IDs and
allows longer IDs within a bounded range. The parser validates syntax only; it
does not verify that the video exists.

### Normalization and security rules

- Trim surrounding whitespace.
- Allow only `http` and `https`.
- Reject opaque URLs, missing hosts, userinfo, and explicit ports.
- Lowercase the host and trim exactly one trailing dot.
- Match the host against an exact allowlist. Do not strip `www.` generically.
- Reject duplicate `v` parameters and malformed query strings.
- Ignore fragments.
- Do not call `path.Clean`; reject traversal, duplicate slashes, and extra path
  segments.
- Reject percent-encoded path segments; only literal supported paths are
  accepted.
- Preserve video ID case.
- Do not include the full raw URL, query string, path, or video ID value in
  errors.

### Errors

- `ErrInvalidURL` — malformed or structurally unsupported URL.
- `ErrUnsupportedHost` — host is not in the allowlist.
- `ErrMissingVideoID` — a supported form has no video ID.
- `ErrInvalidVideoID` — an extracted ID fails the predicate.

Callers branch with `errors.Is`; errors are wrapped with `%w` and lowercase
context.

Taxonomy: a host-only URL or an unrecognized path returns `ErrInvalidURL`. A
recognized video path with no ID returns `ErrMissingVideoID`. An ID that is
present but fails the predicate returns `ErrInvalidVideoID`. A short-link path
such as `youtu.be/watch?v=ID` is treated as an invalid ID, not reinterpreted as
a `/watch` path.

## Consequences

- CLI and future application layers share one URL contract without importing
  infrastructure.
- Rejecting `embed`, `live`, `youtube-nocookie.com`, playlist-only URLs, bare
  IDs, and scheme-less input is deliberate scope control. These can be added
  later with new tests and a superseding ADR.
- Rejecting explicit ports is stricter than browser URL handling but keeps the
  contract simple. Lyro never fetches the submitted URL.
- A syntactically valid but nonexistent video ID parses successfully; the
  metadata layer owns existence checks and must return a separate error.
- YouTube-specific host knowledge lives in the domain layer. The alternative
  would force the CLI to import infrastructure or require an artificial
  re-export.

## Verification

- Table-driven unit tests cover accepted forms, rejected forms, normalization,
  security cases, and ID boundaries.
- A fuzz target asserts that successful parses produce valid IDs and failures
  match exactly one known sentinel.
- No network access, credentials, or third-party dependencies are involved.
