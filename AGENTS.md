# Lyro — Project Engineering Guidelines

## 1. Project Overview

Lyro is a Go-first, terminal-native music lyrics application.

It accepts YouTube Music URLs, extracts song metadata, retrieves matching lyrics through supported providers and displays them inside a beautiful terminal interface.

The project is developed in two phases:

### Phase 1 — Lyrics Retrieval
- YouTube Music URL parsing.
- Song metadata resolution.
- Lyrics provider integration.
- Song matching and lyrics retrieval.
- Bubble Tea TUI.
- Lyrics scrolling and clipboard support.

### Phase 2 — Music Playback
- Audio playback engine.
- Play, pause and resume.
- Seek and volume controls.
- Queue and playlist management.
- Synchronized lyrics.

> Do not implement Phase 2 functionality unless explicitly requested.

## 2. Technology Stack

- Language: Go
- CLI: Cobra
- TUI: Bubble Tea
- Styling: Lip Gloss
- Components: Bubbles
- Metadata: yt-dlp-go (Go library; no YouTube Data API key)
- Lyrics: Genius and compliant lyrics providers
- HTTP: net/http
- Configuration: Viper
- Logging: log/slog
- Testing: Go testing
- Build: Make
- Release: GoReleaser

## 3. Architecture

Follow Clean Architecture principles with pragmatic boundaries.

### Domain
- Contains business entities and domain errors.
- Must not depend on external packages.
- Must not contain HTTP or TUI implementation details.

### Application
- Contains use cases and orchestration.
- Defines interfaces for external dependencies.
- Coordinates metadata and lyrics providers.

### Infrastructure
- Implements external API integrations.
- Handles HTTP requests, response mapping and API errors.
- Must not contain presentation logic.

### CLI
- Handles arguments, commands and flags.
- Uses Cobra.
- Delegates business operations to application services.

### TUI
- Uses Bubble Tea, Bubbles and Lip Gloss.
- Must not make direct HTTP requests.
- Must not contain business logic.
- Must remain responsive during network operations.

## 4. Dependency Rules

- Domain must not depend on other application layers.
- Application may depend on Domain.
- Infrastructure implements Application interfaces.
- CLI and TUI depend on Application abstractions.
- Avoid circular dependencies.
- Use dependency injection at application boundaries.

## 5. Go Coding Standards

- Follow Effective Go and standard Go conventions.
- Prefer small, focused functions.
- Keep packages cohesive.
- Avoid unnecessary abstractions.
- Wrap errors with contextual information.
- Never silently discard errors.
- Use context.Context for I/O operations.
- Set HTTP timeouts.
- Avoid global mutable state.
- Use constructor functions for dependency injection.
- Keep exported APIs minimal.
- Write self-documenting code.
- Add comments to exported declarations.

## 6. Concurrency

- Never block Bubble Tea's Update method with network I/O.
- Use tea.Cmd for asynchronous operations.
- Respect context cancellation.
- Avoid goroutine leaks.
- Protect shared mutable state.
- Do not introduce concurrency without a clear benefit.

## 7. API Integration

- Use net/http for HTTP providers such as Genius.
- Configure request timeouts.
- Handle non-2xx responses.
- Validate API responses.
- Support rate-limit responses.
- Never hardcode API keys.
- Never log secrets.
- Do not assume YouTube channel names are always artist names.
- Do not bypass provider access restrictions.
- Respect API terms and copyright restrictions.

### YouTube metadata integration

YouTube metadata is resolved with the `github.com/0x404Arch/yt-dlp-go` library.
Do not reintroduce the YouTube Data API or require a Google API key, and do not
shell out to the `yt-dlp` executable.

- Pass only a validated video ID to the library; never forward the raw user URL.
- Inject an `http.Client` with an explicit timeout and respect context
  cancellation.
- Bound and validate the response: the returned ID must match, the title must be
  non-blank and the duration must be positive.
- Treat the library as a rolling dependency. Its InnerTube client profiles can
  go stale; update it and test metadata resolution after upgrading.
- Never log raw URLs or provider payloads, and never include them in
  user-facing errors.
- Do not implement downloads, playback or audio streaming in Phase 1.

## 8. Testing

- Write unit tests for domain and application logic.
- Use table-driven tests where appropriate.
- Mock external dependencies through interfaces.
- Use httptest for HTTP client tests.
- Use a fake video client for the YouTube metadata adapter; unit tests must not
  require network access.
- Test invalid URLs and malformed responses.
- Test API failures and context cancellation.
- Test Bubble Tea state transitions.
- Avoid tests that require real API credentials.

## 9. Phase Boundaries

Phase 1 is the current development target.

Do not introduce:
- Audio playback.
- Audio decoding.
- Audio streaming.
- Playback queue.
- Karaoke synchronization.
- Playlist management.

Keep the domain architecture extensible for Phase 2 without implementing speculative abstractions.

## 10. Engineering Workflow

Before implementing a major feature:

1. Inspect the existing code.
2. Explain the proposed implementation.
3. Identify affected packages and tests.
4. Implement incrementally.
5. Run formatting, tests and static analysis.
6. Review the final diff.

Never rewrite working code unnecessarily.

Never invent APIs or library methods.

Verify external library behavior against official documentation.

## 11. Quality Gates

Before considering a task complete, run:

- gofmt
- go vet ./...
- go test ./...
- golangci-lint run

Also verify that the project builds.

## 12. Documentation

- Keep README.md user-focused.
- Keep architecture decisions in docs/decisions/.
- Update ROADMAP.md when feature status changes.
- Update LLD.md when internal design changes materially.
- Document important trade-offs.

## 13. AI-Assisted Development

AI-generated code must be reviewed.

Do not:
- Implement an entire feature without understanding its dependencies.
- Add unnecessary dependencies.
- Ignore compiler warnings or test failures.
- Modify unrelated files.
- Claim tests passed without executing them.
- Replace existing architecture without justification.


## 14. File Creation Guidelines

- Do not create empty placeholder files.
- Create files only when they have a clear implementation purpose.
- Inspect the existing project structure before creating new files.
- Follow the established package structure and naming conventions.
- Avoid creating unnecessary abstractions or splitting small implementations across multiple files.
- Create tests alongside the functionality they validate.
- Update documentation when architectural decisions or public behavior change.
- Do not overwrite existing files without inspecting their contents.

---