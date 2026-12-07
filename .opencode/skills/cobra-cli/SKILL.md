---
name: cobra-cli
description: Use when creating or changing Lyro's command-line interface, Cobra commands, flags, arguments, help text, exit codes, and terminal output.
---

# Cobra CLI

## Purpose

Define a predictable command-line experience for Lyro using Cobra.

## Product Contract

The primary user flow is:

```bash
lyro <youtube-or-youtube-music-url>
```

The command should validate the input, resolve the song details, search for lyrics, and print the result. Keep the first version focused on this single workflow.

## Command Design

- Keep the root command responsible for application setup and command registration.
- Use a focused command implementation for the lyrics lookup flow.
- Treat the URL as a positional argument unless a documented use case requires a flag.
- Validate argument count and URL shape before starting network requests.
- Provide useful `Use`, `Short`, and `Long` descriptions.
- Keep help output concise and include a realistic usage example.
- Avoid adding subcommands for hypothetical future functionality.

## Input Validation

- Accept supported YouTube and YouTube Music URL forms only.
- Parse URLs using `net/url`; do not extract IDs with fragile string slicing.
- Reject malformed URLs, unsupported hosts, missing video IDs, and empty input.
- Do not assume every URL query parameter is meaningful.
- Keep URL parsing logic outside Cobra command callbacks so it can be unit tested independently.

## Output and Exit Behaviour

- Print lyrics and normal user-facing results to stdout.
- Print diagnostics and actionable errors to stderr.
- Return errors to the command boundary; do not call `os.Exit` deep inside application code.
- Ensure the process exits non-zero for invalid input, provider failures, no matching song, or lyrics retrieval failures.
- Do not print raw API responses, access tokens, or stack traces to ordinary users.
- Keep terminal output readable when stdout is redirected or piped.

## Separation of Responsibilities

Cobra command code should:
1. Read and validate CLI arguments.
2. Obtain configured application dependencies.
3. Invoke an application use case.
4. Format the result for terminal output.
5. Convert failures into clear CLI errors.

It should not contain HTTP request construction, Genius matching algorithms, or provider-specific parsing.

## Testing

Test:
- No argument and too many arguments.
- Valid YouTube and YouTube Music URLs.
- Invalid URL and unsupported host.
- Missing video ID.
- Application success and failure paths.
- Output and exit behaviour where the command structure permits it.

Prefer injected dependencies or small command constructors over global state to make command tests deterministic.

## Do Not

- Do not build an interactive TUI for the initial simple output unless explicitly requested.
- Do not add playback commands in the current phase.
- Do not silently accept arbitrary URLs.
- Do not make network requests during argument validation.
