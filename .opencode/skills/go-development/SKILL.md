---
name: go-development
description: Use when implementing or reviewing Go code in Lyro, including package design, error handling, context propagation, HTTP clients, configuration, and idiomatic Go practices.
---

# Go Development

## Purpose

Apply consistent, idiomatic, maintainable Go practices across Lyro. Lyro is a small CLI application; prefer straightforward code over unnecessary abstractions.

## Project Context

Lyro accepts a YouTube or YouTube Music URL, extracts the video ID, resolves available video/song metadata, searches Genius for a matching song, retrieves lyrics through a permitted method, and prints the result in the terminal.

Current scope is lyrics lookup only. Do not introduce playback, queues, synchronized lyrics, databases, background services, or speculative Phase 2 abstractions unless explicitly requested.

## Engineering Principles

- Prefer the Go standard library when it is sufficient.
- Keep packages cohesive and APIs small.
- Use dependency injection through constructors and interfaces at genuine integration boundaries.
- Avoid global mutable state and package-level service singletons.
- Do not create interfaces solely to mock a single trivial function.
- Keep domain and application logic independent of CLI frameworks and external API clients.
- Use clear names; avoid clever abbreviations.
- Keep functions focused and return errors rather than hiding failures.

## Errors

- Return errors with useful context using `%w` when wrapping: `fmt.Errorf("resolve video metadata: %w", err)`.
- Handle errors at the layer that can make a meaningful decision.
- Do not log an error and then return the same error unless there is a clear reason; avoid duplicate logs.
- Do not use `panic` for expected runtime failures such as invalid URLs, network errors, missing metadata, or API failures.
- Use sentinel or typed errors only where callers need to branch on them.

## Context and I/O

- Accept `context.Context` as the first parameter for operations that perform I/O or may be cancelled.
- Propagate the caller's context to HTTP requests.
- Set explicit HTTP client timeouts.
- Bound response-body reads where practical.
- Always close response bodies.
- Do not perform network calls from presentation rendering functions.

## Configuration and Secrets

- Read API credentials from environment variables or the configured application settings.
- Never commit `.env` files, tokens, or credentials.
- Validate required configuration at startup or immediately before the dependent operation.
- Never print secrets in logs or error messages.
- Keep `.env.example` limited to variable names and safe placeholders.

## Code Quality

- Run `gofmt` on changed Go files.
- Keep imports clean and grouped.
- Ensure exported identifiers have useful Go doc comments.
- Make headers and package APIs easy to understand.
- Add comments to explain non-obvious decisions, not restate code.
- Avoid unnecessary dependencies.

## Expected Workflow

1. Read `AGENTS.md` and relevant architecture documents.
2. Inspect the existing package conventions before changing code.
3. Identify the smallest cohesive change.
4. Implement with explicit error handling and context propagation.
5. Add or update tests.
6. Run `gofmt`, `go vet ./...`, and relevant tests.
7. Report files changed, decisions, tests run, and known limitations.

## Do Not

- Do not invent provider capabilities.
- Do not add a database or persistence layer without a requirement.
- Do not add retries blindly; retry only appropriate transient failures and respect provider rate limits.
- Do not claim tests passed unless they were actually run.
