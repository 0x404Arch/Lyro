---
description: Implement an approved Lyro feature or task
---

Implement the following approved feature or task.

Task:
$ARGUMENTS

### Workflow

1. Read `AGENTS.md` and relevant project documentation.
2. Inspect the current implementation.
3. Check whether an approved implementation plan exists.
4. Use the Orchestrator to coordinate the work.
5. Assign domain-specific work to the appropriate specialist.
6. Use Programmer for general Go implementation.
7. Use Tester for relevant tests.

### Implementation Rules

- Follow the existing architecture and package boundaries.
- Follow idiomatic Go conventions.
- Keep functions focused and readable.
- Prefer explicit dependencies over global state.
- Use `context.Context` for operations involving I/O.
- Handle errors explicitly and provide useful context.
- Avoid unnecessary interfaces and abstractions.
- Avoid hardcoded credentials, tokens, and secrets.
- Do not introduce dependencies without justification.
- Keep CLI output separate from application logic.
- Do not block the CLI with unnecessary background work.
- Do not implement out-of-scope functionality.

### Project Constraints

Lyro Phase 1 is a CLI application.

The current command flow is:

`lyro <youtube-url>`

Expected workflow:

1. Validate the URL.
2. Extract the YouTube video ID.
3. Retrieve song metadata.
4. Search for the matching song.
5. Retrieve lyrics through an authorized provider.
6. Display song information and lyrics in the terminal.

Do not implement audio playback, playlists, synchronized lyrics, or an interactive TUI unless explicitly requested.

### Validation

After implementation:

1. Format Go files.
2. Run relevant unit tests.
3. Run `go test ./...`.
4. Run `go vet ./...` where applicable.
5. Build the application.
6. Fix regressions introduced by the changes.

### Expected Output

- Summary of changes.
- Files created or modified.
- Design decisions.
- Tests executed and their results.
- Known limitations.
- Remaining work.

Do not claim a test passed unless it was actually executed.
