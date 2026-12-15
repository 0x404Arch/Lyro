# ADR 0003: Genius Song Search and Matching

- Status: Amended by ADR 0007 (lyrics retrieval from song pages)
- Date: 2026-12-07
- Deciders: Lyro project owner

> ADR 0007 composes this search and matching with Genius song pages to retrieve
> full lyrics. Statements below that lyrics retrieval is out of scope or that
> Lyro does not read song pages are superseded by that decision.

## Context

Phase 1 must eventually retrieve lyrics for a song identified by a YouTube or
YouTube Music URL. YouTube video metadata does not reliably expose the performing
artist or album, so `domain.Song.Artist` and `domain.Song.Album` remain empty
after metadata resolution. Before lyrics retrieval can be built, Lyro needs a
deterministic way to search Genius by title and, when known, artist, and to
choose the correct result without silently guessing.

The public Genius API exposes `GET /search`. It returns song metadata and a
Genius song ID, but it does **not** return full lyrics. Lyrics retrieval is a
separate technical and policy problem and is explicitly out of scope for this
decision.

ADR 0002 deliberately made the `LyricsProvider` port coarse so Genius search,
ranking and matching stay inside the adapter and a Genius song ID never reaches
the application layer. This ADR follows that decision while adding only the
search and matching capability, before a lyrics provider can exist.

## Decision

### Placement

All Genius search and matching code lives in
`internal/infrastructure/genius`:

| File | Responsibility |
| --- | --- |
| `client.go` | HTTP request, status classification, response decoding, candidate mapping. |
| `query.go` | Conservative title cleaning, query construction and contextual version detection. |
| `match.go` | Pure normalization, similarity scoring, deduplication, acceptance and ambiguity. |

`match.go` imports no `net/http` and has no globals, clock, randomness or
map-iteration-dependent decisions. Matching can therefore be tested without
network access.

### No application port in this milestone

No `SongSearcher` or `SongMatcher` application port is introduced. There is no
application consumer yet, and a provider-neutral candidate type would either
rename Genius concepts (`title_with_featured`, `primary_artist`,
`featured_artists`, `lyrics_state`) or discard them and produce worse matches.
A port with no use case is speculative abstraction.

When lyrics retrieval lands, the Genius adapter will implement ADR 0002's
existing `application.LyricsProvider` and compose `buildQuery → Search → Match`
internally. The provider-specific `Candidate` type stays inside the package.

### Public infrastructure surface

```go
type Candidate struct {
    ID                int
    Title             string
    TitleWithFeatured string
    Artist            string
    FeaturedArtists   []string
    Album             string
    URL               string
    LyricsState       string
}

func NewClient(accessToken string, httpClient *http.Client) (*Client, error)
func (c *Client) Search(ctx context.Context, song domain.Song) ([]Candidate, error)
func Match(song domain.Song, candidates []Candidate) (Candidate, error)
```

`Search` performs query construction and HTTP. `Match` is pure. No convenience
method composes them yet; the future lyrics adapter will do so.

### Query construction

YouTube titles mix packaging with identity: `"Artist - Song (Official Video)
(4K Remaster)"` names one song. Genius search matches phrases literally, so the
full title can return nothing at all. The query is therefore built from a cleaned
title plus an artist credit.

The artist credit comes from `Song.Artist` when the source supplies one.
Otherwise a leading `Artist - Song` segment is used **only** when it names the
video's channel, ignoring spaces and packaging words such as `VEVO`, `Official`,
`Topic`, `Music`, `Records`, `Channel`, `TV` and `YouTube`. The channel is never
used as the artist on its own: it confirms a credit the title already states.
Channels may be labels, aggregators or promoter accounts.

Cleaning is conservative. A bracketed segment or trailing separator segment is
removed when every word in it is packaging (`official`, `video`, `audio`,
`lyrics`, `visualizer`, `mv`, `hd`, `4k`, `remastered`, `explicit`, `clean`, ...)
or a release number. Version wording such as live, acoustic, remix, cover,
sped-up and slowed is preserved. Featured credits are removed from the query text
but remain available to matching, which reads the raw title.

If the first request returns no usable song hits, `Search` retries exactly once
with a looser query: the leading title segment with every bracketed group
removed. Other failures are never retried, so a rate limit, a rejected token or a
server error costs one request. At most two requests are made per lookup.

If cleaning yields a blank title, the trimmed original is used. If that is also
blank, `Search` returns `ErrEmptyQuery` without making a request. The outbound
query is capped at 300 runes.

### Matching

Normalization lowercases text, unifies typographic quotes and dashes, converts
`&` to `and`, removes apostrophes, replaces all non-letter/non-digit runes with
spaces, and preserves Unicode. No transliteration is performed.

A song is scored under every plausible reading of its title when no artist
metadata exists: the title as given, `"Artist - Song"` (leading credit) and
`"Song - Artist"` (trailing credit). Each candidate keeps the reading that
explains it best. A wrong reading cannot win, and promoter channels that upload
artist videos under their own name still match.

Title similarity combines token-set Dice (`0.70`) and rune-bigram Dice
(`0.30`). Exact normalized equality, including punctuation-only differences,
scores `1.0`. Artist similarity takes the maximum of normalized similarity,
an asymmetric credit-coverage measure and per-artist comparisons, so a
collaboration credited as `A & B` can match a candidate whose primary artist is
`A` and featured artist is `B`. A leading `the` is ignored. A match against a
featured credit alone is halved, so a cover that lists the original artist as a
guest cannot tie with the original recording.

Version markers are detected contextually. Bracketed segments, text after
` - `, ` – `, ` — `, ` | `, ` / `, ` ~ ` or ` • `, and strong unbracketed
markers such as `remix`, `sped up`, `slowed`, `nightcore` and `8d` are
considered. Bare `live`, `cover` and `acoustic` are not treated as versions
anywhere: "Live Forever" and "Cover Me" are song titles. Strong mismatches cost
`0.30`, medium mismatches cost `0.16`, and the total penalty is capped at `0.45`.
`remaster` and `remastered` are ignored so canonical remasters do not receive an
explicit version penalty.

Featured credits provide a small `+0.03` bonus or `-0.04` penalty; version
incompatibility always dominates.

Scores combine title and artist (`0.65` title, `0.35` artist) when the artist is
known; otherwise the title score is used alone. Candidates are deduplicated by
normalized primary artist, normalized title and version flags, keeping the
lowest Genius ID. Acceptance requires:

| Gate | Artist known | Artist unknown |
| --- | --- | --- |
| Title score | `>= 0.55` | `>= 0.70` |
| Artist score | `>= 0.65` | n/a |
| Total score | `>= 0.72` | `>= 0.82` |
| Ambiguity margin | `< 0.08` | `< 0.10` |

The artist gate is stricter than the initial `0.45` proposal because a partial
bigram overlap between different names (for example "Artist A" and "Artist B")
would otherwise pass. The credit-coverage measure preserves legitimate
collaboration matches while rejecting different credits.

If no candidate passes, `Match` returns an error wrapping
`domain.ErrSongNotFound`. If the top two accepted candidates are within the
ambiguity margin, it returns `domain.ErrAmbiguousSongMatch` rather than picking
one. Exact ties above the gate are always ambiguous. This means title-only
inputs deliberately produce more refusal outcomes; that is preferable to
silently selecting the wrong song.

### Errors

| Error | Meaning |
| --- | --- |
| `domain.ErrSongNotFound` | No usable search results or no candidate above threshold. |
| `domain.ErrAmbiguousSongMatch` | Multiple credible results within the ambiguity margin. |
| `genius.ErrMissingToken` | Client constructed without an access token. |
| `genius.ErrEmptyQuery` | Blank title; no request was made. |
| `genius.ErrNoResults` | Zero usable song hits; wraps `domain.ErrSongNotFound`. |
| `genius.ErrLowConfidence` | Hits existed but none passed; wraps `domain.ErrSongNotFound`. |
| `genius.ErrRequestFailed` | Transport failure, 5xx or unexpected status. |
| `genius.ErrRateLimited` | HTTP 429. |
| `genius.ErrUnauthorized` | HTTP 401 or 403. |
| `genius.ErrInvalidResponse` | Malformed JSON, missing envelope, malformed song hit, meta-status mismatch or oversized body. |

Outcome errors wrap both the adapter sentinel and the domain sentinel with
multiple `%w` verbs, so callers can branch at either level. Errors never contain
the token, request URL, search terms or response body.

### HTTP safeguards

- `Authorization: Bearer` header; the token is never placed in the URL.
- Caller context propagation and a 10-second default timeout.
- Response bodies bounded to 1 MiB and always closed.
- Non-2xx status classified before decoding.
- `meta.status` validated even after a 2xx HTTP response.
- Non-song hits filtered; malformed song hits rejected instead of silently
  skipped.
- Transport errors unwrap `*url.Error` so the URL and search terms are not
  echoed.

## Consequences

- Lyrics retrieval can later compose the existing search and matching without
  changing the application contract or exposing Genius IDs.
- Title-only matching is strict and will return more no-match and ambiguity
  errors. That is a deliberate correctness trade-off.
- Thresholds are heuristic and isolated as constants. They must be tuned
  against real YouTube fixtures before they are considered final.
- Genius search ordering is never used for selection.
- No caching, pagination or retries are added. Repeated searches in a future
  lyrics flow may need caching once measured.
- Deduplication prevents duplicate hits from causing false ambiguity while
  keeping studio and live versions distinct.
- The exported `Candidate` type is infrastructure-only. It must not be used as
  an application contract.
- The API's terms restrict commercial use without a license; Lyro does not
  scrape lyrics or bypass access restrictions.

## Verification

- `query_test.go` covers title cleaning, packaging words, version preservation,
  feature-credit removal, title-credit derivation, channel confirmation, blank
  title rejection, fallback queries and query bounds.
- `match_test.go` covers normalization, Unicode, similarity, exact matches,
  better-later results, wrong artists, collaborations, version mismatches,
  "Live Forever", remaster handling, title-credit readings, promoter uploads,
  deduplication, ambiguity, low confidence and deterministic repeated selection.
- `client_test.go` covers constructor validation, request shape and headers,
  token non-leakage, HTTP and meta status classification, malformed responses,
  empty and non-song hits, candidate mapping, the 1 MiB bound, blank-title
  short-circuiting, the single fallback request, context cancellation and
  transport failures.
- No test uses a live Genius credential or network endpoint.
