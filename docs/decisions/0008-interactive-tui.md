# ADR 0008: Interactive Bubble Tea TUI

- Status: Accepted
- Date: 2026-12-15
- Deciders: Lyro project owner

## Context

ADR 0007 wired Genius search, matching and lyrics retrieval into
`application.LookupService`, so the end-to-end flow can now return complete
lyrics. The project owner requested a Bubble Tea interface and specified its
entry points:

- `lyro` opens the interface with a URL prompt.
- `lyro <url>` opens the interface with that song already loading.
- The interface is only used in a terminal; piped and redirected output remains
  plain text.

The existing CLI contract and architecture rules still apply: the TUI must not
perform HTTP requests, must not contain business logic, and must not block the
Bubble Tea event loop with network I/O. This ADR resolves the TUI item deferred
in ADR 0004; clipboard support remains deferred.

## Decision

### Package and architecture

The interface lives in `internal/tui`:

| File | Responsibility |
| --- | --- |
| `model.go` | State, Elm `Init`/`Update`, key handling, async messages. |
| `view.go` | Input, loading, lyrics and error screens. |
| `text.go` | Lyrics sanitization, wrapping and duration formatting. |
| `styles.go` | Lip Gloss adaptive styles. |
| `run.go` | `Runner` that starts the Bubble Tea program. |

`internal/tui` depends on `application` and `domain` through a small port:

```go
type Lookup interface {
    Lookup(ctx context.Context, rawURL string) (application.LookupResult, error)
}
```

`*application.LookupService` satisfies it. The TUI never imports
`internal/infrastructure` and never calls a provider directly.

### CLI integration

`internal/cli` gains `TUI`, `TUIFactory`, `Options`, `RunWithOptions` and
`NewRootCommandWithOptions`. The existing `Run` and `NewRootCommand` remain as
plain-text wrappers so existing callers and tests keep their behaviour.

`Options.Interactive` is set by the composition root after checking that stdin
and stdout are terminals. When it is true and `--no-tui` is not set, the command
runs the TUI instead of printing text. With no URL, the TUI opens the input
screen; with one URL, the URL is validated before the TUI is constructed and is
passed as the initial lookup.

`--no-tui` forces plain-text output. Non-interactive runs always use plain text,
and `lyro` with no arguments outside a terminal remains a usage error.

### Composition and deferred configuration

`cmd/lyro` builds a `tui.Runner` with a `lazyLookup`. The lookup service is
constructed on the first interactive lookup, not when the interface opens. This
lets `lyro` show its URL prompt even before `GENIUS_TOKEN` is needed; a missing
token is reported inside the TUI when the first lookup starts.

### Model states and async work

The model has four explicit states: input, loading, ready and error. Provider
work runs only inside a `tea.Cmd`. Every request carries a monotonically
increasing ID. A result whose ID no longer matches the active request is
ignored, so a slow earlier request cannot overwrite newer state.

Each request has a `context.WithCancel` derived from the program context.
`esc` during loading cancels the request and invalidates its ID. Quitting
cancels the in-flight request. The `Runner` starts the program with
`tea.WithAltScreen()` and `tea.WithContext(ctx)`.

### Rendering and input

- `bubbles/textinput` handles URL entry.
- `bubbles/spinner` indicates loading.
- `bubbles/viewport` provides line and page scrolling.
- `lipgloss` provides adaptive styles.
- Lyrics are wrapped to the terminal width before entering the viewport, so
  resizing does not require re-parsing provider text.
- Blank lines between song sections are preserved.
- Metadata and lyrics pass through sanitizers that remove C0, DEL and C1 control
  characters, including `ESC`, so provider text cannot inject terminal
  sequences.
- The viewport height is derived from the wrapped header and footer heights,
  keeping the footer visible.
- The viewport is padded to the wrapped content width, so the gutter never
  pushes a line past the terminal edge.
- A zero terminal size falls back to 80x24 instead of rendering a placeholder.
- Resizing preserves the current scroll position; a new result resets to the
  top.

### Keyboard contract

| Key | Action |
| --- | --- |
| `enter` | Start a lookup from the input screen. |
| `↑`/`↓`, `j`/`k` | Scroll one line. |
| `pgup`/`pgdn` | Scroll one page. |
| `home`/`end`, `g`/`G` | Jump to the top or bottom. |
| `esc` | Cancel loading, or return to the input screen. |
| `?` | Toggle the help panel. |
| `q` / `ctrl+c` | Quit. |

In the input screen, printable keys including `q` are text, not shortcuts.

### Dependencies

Bubble Tea, Bubbles and Lip Gloss are direct dependencies again, as anticipated
by ADR 0006. They remain confined to `internal/tui`; no TUI type crosses into
the application or domain layers.

## Consequences

- The CLI can serve both interactive terminals and scripted output without
  duplicating the lookup flow.
- Missing configuration no longer prevents the URL prompt from opening, but it
  is surfaced only when the first lookup runs.
- The TUI depends on terminal capabilities and is intentionally not exercised
  by an end-to-end test harness. Model transitions, async messages, scrolling,
  resizing, cancellation and rendering helpers are unit tested deterministically.
- Playback, synchronized lyrics, queues and clipboard support remain out of
  scope.
- The TUI does not log while the alternate screen is active, avoiding log output
  corrupting the interface.

## Verification

- `internal/tui/model_test.go` covers initial state, command-line URL loading,
  input submission, validation, friendly errors, stale results, cancellation,
  scrolling, help toggling, quit keys, returning to input, resize/scroll
  preservation, viewport width fit, zero-size fallback, nil lookup and runner
  validation.
- `internal/tui/text_test.go` covers wrapping, long words, blank lines,
  sanitization and duration formatting.
- `internal/cli/cli_test.go` covers TUI launch with and without a URL, the
  `--no-tui` fallback, invalid URLs, factory failures, nil TUI factories and
  non-interactive no-argument usage.
- `cmd/lyro/main_test.go` verifies that opening the TUI does not require a token
  before the first lookup.
- `gofmt`, `go vet ./...`, `go test ./...` and `go build ./...` remain the
  quality gates.
