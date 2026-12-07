# 🎵 Lyro: Music, Lyrics, and the Terminal

Lyro is a terminal-based lyrics application built with Go. It lets you look up songs using YouTube Music URLs, retrieve song metadata, find matching lyrics, and read them directly in your terminal through an interactive TUI.

Built for developers and terminal enthusiasts who enjoy music without leaving their command-line environment.

> A remake of an older project: Lyro is the Go rewrite of an earlier project originally built using Flutter. The goal is to re-imagine the original idea as a lightweight, terminal-native application with a cleaner architecture.

---

## Overview

Lyro aims to bring music discovery and lyrics directly into the terminal.

Instead of switching between a music application, browser, and lyrics website, Lyro provides a unified terminal interface for looking up songs and following their lyrics.

The project is being developed incrementally, with lyrics lookup as the initial focus and music playback planned for a later phase.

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
| yt-dlp (external) | Song metadata |
| Genius API | Song and lyrics discovery |

## Architecture

Lyro follows a modular architecture inspired by Clean Architecture principles.

```mermaid
```

> The architecture keeps application logic independent of external APIs and presentation frameworks, making it easier to extend and maintain.

## Get Started

Lyro currently resolves song metadata from a YouTube or YouTube Music URL.
Lyrics lookup, the interactive TUI and playback are not implemented yet.

### Requirements

- Go 1.24 or newer.
- `yt-dlp` installed and available on `PATH`.

Lyro does **not** use the YouTube Data API and does **not** require a Google API
key. Install and keep `yt-dlp` current, because YouTube extraction changes
frequently:

```bash
# macOS
brew install yt-dlp

# Linux (or use your distribution package)
pipx install yt-dlp

# Windows
winget install yt-dlp
```

### Build and run

```bash
go build ./cmd/lyro
./lyro "https://music.youtube.com/watch?v=dQw4w9WgXcQ"
```

Alternatively, build and run in one step with the repository script:

```bash
./scripts/run.sh "https://music.youtube.com/watch?v=dQw4w9WgXcQ"
```

Example output:

```text
Title: Rick Astley - Never Gonna Give You Up (Official Video)
Channel: Rick Astley
Duration: 3:33
Video ID: dQw4w9WgXcQ
```

`Artist:` and `Album:` lines appear only when a provider supplies those values;
`yt-dlp` does not reliably identify the performing artist or album, so Lyro
records the channel separately and does not guess. Duration is printed as
`m:ss`, or `h:mm:ss` for videos an hour or longer.

Only metadata resolution is wired to the CLI in this milestone. Lyrics lookup,
the interactive TUI and playback remain later work.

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