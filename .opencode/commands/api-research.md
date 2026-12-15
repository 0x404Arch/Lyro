---
description: Research and evaluate external APIs for Lyro integrations
---

Research the following API, provider, or integration requirement.

Research topic:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant project documentation.
2. Use the API Researcher agent as the primary researcher, if available.
3. Use Oracle to evaluate architectural implications.
4. Coordinate findings through the Orchestrator.
5. Consult official provider documentation first.
6. Use secondary sources only to supplement official documentation.

### Research Areas

Investigate:

- Provider capabilities.
- Official API documentation.
- Available endpoints.
- Authentication requirements.
- Request and response formats.
- Rate limits and quotas.
- Pricing and usage restrictions.
- Licensing and terms of service.
- Data availability.
- Error responses.
- Reliability and service limitations.
- Go SDK availability, if relevant.
- Maintenance and community support.

### Lyro-Specific Requirements

For YouTube integration, investigate:

- Supported YouTube URL formats.
- Video ID extraction.
- Metadata availability through the `yt-dlp-go` library.
- Song title, channel and duration extraction.
- Library pinning, InnerTube client-profile staleness and upgrade requirements.
- Request safety: only the validated video ID is sent, HTTP timeouts are
  explicit, context cancellation is respected and responses are validated.

Do not propose the YouTube Data API or a Google API key. Lyro deliberately avoids
that dependency.

For Genius integration, investigate:

- Song search capabilities.
- Song metadata availability.
- Search result matching.
- Whether full lyrics retrieval is officially supported.
- API limitations and applicable terms.

Important:

Do not assume Genius provides a supported public endpoint for retrieving complete lyrics.

Treat song search, metadata retrieval, and lyrics retrieval as separate capabilities.

Do not recommend bypassing anti-bot protections, authentication, rate limits, or provider restrictions.

### Evaluation

Compare viable providers based on:

- Functional suitability.
- Documentation quality.
- Reliability.
- Cost.
- Legal and licensing considerations.
- Integration complexity.
- Long-term maintainability.

### Expected Output

1. Research summary.
2. Official documentation references.
3. Verified capabilities.
4. API limitations.
5. Authentication and quota requirements.
6. Provider comparison.
7. Recommended integration approach.
8. Risks and unresolved questions.

Clearly distinguish verified facts from assumptions.

Research only. Do not implement the integration unless explicitly requested.
