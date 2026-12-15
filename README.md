# 🎵 Lyro: Music, Lyrics, and the Terminal

Lyro is a terminal-based lyrics application built with Go. It lets you look up songs using YouTube Music URLs, retrieve song metadata, find matching lyrics, and read them directly in your terminal.

Built for developers and terminal enthusiasts who enjoy music without leaving their command-line environment.

> A remake of an older project: Lyro is the Go rewrite of an earlier project originally built using Flutter. The goal is to re-imagine the original idea as a lightweight, terminal-native application with a cleaner architecture.

---

## Overview

Lyro aims to bring music discovery and lyrics directly into the terminal.

Instead of switching between a music application, browser, and lyrics website, Lyro provides a unified terminal interface for looking up songs and following their lyrics.

The project is being developed incrementally, with lyrics lookup and an interactive terminal interface as the initial focus and music playback planned for a later phase.

## Features

### Phase 1 — Lyrics Lookup

- YouTube Music URL Support — Provide a YouTube Music URL to look up a song.
- Song Metadata — Retrieve available song information, including title, artist, album, and duration.
- Lyrics Search — Find lyrics matching the identified song.
- Interactive TUI — Read lyrics through a terminal-based interface.
- Scrollable Lyrics — Navigate long lyrics comfortably.
- Keyboard Navigation — Interact with the application using keyboard shortcuts.

### Phase 2 — Music Player

- Music Playback — Play supported audio sources.
- Playback Controls — Play, pause, resume, skip, and seek.
- Queue Management — Add, remove, and manage tracks.
- Volume Control — Adjust playback volume.
- Synchronized Lyrics — Display lyrics in sync with playback.
- Karaoke Mode — Highlight lyrics as the song progresses.

## Tech Stack

| Technology | Purpose |
| --- | --- |
| Go | Core application |
| Cobra | CLI commands and argument parsing |
| Bubble Tea | Terminal UI framework |
| Lip Gloss | Terminal styling |
| Bubbles | Reusable TUI components |
| yt-dlp-go | Song metadata |
| Genius API | Song search and matching |
| Genius song pages | Full lyrics retrieval |

## Architecture

Lyro follows a modular architecture inspired by Clean Architecture principles.

```mermaid
flowchart LR
    CLI[cmd/lyro] --> APP[application]
    CLI --> TUI[internal/tui]
    TUI --> APP
    CLI --> DOM[domain]
    TUI --> DOM
    APP --> DOM
    APP --> YT[youtube adapter]
    APP --> GENIUS[Genius adapter]
    YT --> LIB[yt-dlp-go]
    GENIUS --> API[Genius API]
    GENIUS --> PAGE[Genius song page]
```

> The architecture keeps application logic independent of external APIs and presentation frameworks, making it easier to extend and maintain.

## Get Started

Lyro resolves song metadata from a YouTube or YouTube Music URL, matches the
song on Genius, and shows its lyrics. In a terminal it opens an interactive
interface; when output is piped or redirected it prints plain text instead.
Music playback is not implemented yet.

### Requirements

- Go 1.24 or newer.
- A Genius client access token in `GENIUS_TOKEN`.

> Lyro does **not** use the YouTube Data API and does **not** require a Google API key, Python, or the `yt-dlp` executable. Metadata is read through the [`yt-dlp-go`](https://github.com/0x404Arch/yt-dlp-go) library, which talks to YouTube's player API directly.

The Genius token is used only for the search API request. Lyro fetches the
matched song page to read the full lyrics and never sends the token to that page.

### Configure credentials

Copy the example file and fill in your Genius token:

```bash
cp .env.example .env
```

`./scripts/run.sh` loads `.env` from the repository root for development runs; a
variable already exported in your shell takes precedence. The compiled binary
itself never reads `.env`, so export the variable when you run it directly:

```bash
export GENIUS_TOKEN="your_token"
./lyro
```

### Build and run

```bash
go build ./cmd/lyro

# Open the interactive URL prompt.
./lyro

# Open the interactive interface with a song already loading.
./lyro "https://music.youtube.com/watch?v=dQw4w9WgXcQ"

# Print plain text instead of opening the interface.
./lyro --no-tui "https://music.youtube.com/watch?v=dQw4w9WgXcQ"
```

Alternatively, build and run in one step with the repository script:

```bash
./scripts/run.sh "https://music.youtube.com/watch?v=dQw4w9WgXcQ"
```

### Interactive interface

The interface opens automatically when both standard input and standard output
are terminals. Pipes, redirects and CI runs fall back to plain-text output.

| Key | Action |
| --- | --- |
| `enter` | Look up the URL in the input field. |
| `↑` / `↓`, `j` / `k` | Scroll one line. |
| `pgup` / `pgdn` | Scroll one page. |
| `home` / `end`, `g` / `G` | Jump to the top or bottom of the lyrics. |
| `esc` | Cancel a lookup, or return to the URL prompt. |
| `?` | Toggle the keyboard help panel. |
| `q` / `ctrl+c` | Quit. |

Plain-text output looks like this:

```text
Title: Example Song (Official Video)
Artist: Example Artist
Channel: Example Artist
Duration: 3:33
Video ID: dQw4w9WgXcQ
Source: genius

[Verse 1]
First line of the lyrics
Second line of the lyrics

[Chorus]
Another line of the lyrics
```

`Artist:` and `Album:` lines appear only when a provider supplies those values;
the YouTube player response identifies the channel author, not necessarily the
performing artist, so Lyro records the channel separately and does not guess.
Duration is printed as `m:ss`, or `h:mm:ss` for videos an hour or longer. The
metadata block is followed by the lyrics source and the lyrics text, separated by
one blank line.

Lyrics lookup and the interactive interface are implemented; playback remains
later work. Users are responsible for complying with Genius's terms and
applicable copyright law.

## Project Background

Lyro is a continuation of an older personal project originally developed using Flutter.

The original application explored the idea of combining music links and lyrics discovery into a single experience. This remake revisits that idea with a different technical direction:
- From a Flutter application to a Go-based CLI.
- From a traditional graphical interface to an interactive terminal UI.
- From a mobile-first implementation to a terminal-native experience.
- From an initial prototype to a more modular and maintainable architecture.

The objective isn't simply to port the old application. It's to rebuild the concept around Go and explore what's possible with modern terminal interfaces.

## Contributing

Contributions, suggestions, and feedback are welcome.

If you find a bug or have an idea for a feature, feel free to open an issue or submit a pull request.

## License

This project is licensed under the [MIT License](LICENSE).

---