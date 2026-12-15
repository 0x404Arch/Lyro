package tui

import (
	"fmt"
	"strings"
)

const gutter = "  "

func (m Model) inputView() string {
	var b strings.Builder

	b.WriteString(m.headerView("Lyro"))
	b.WriteString("\n")
	b.WriteString(indentBlock(mutedStyle.Render(wrapText(
		"Read the lyrics of a YouTube Music track without leaving the terminal.",
		m.contentWidth(),
	)), gutter))
	b.WriteString("\n\n")
	b.WriteString(gutter + mutedStyle.Render("YouTube Music URL"))
	b.WriteString("\n")
	b.WriteString(gutter + m.input.View())
	b.WriteString("\n")

	if m.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(indentBlock(errorStyle.Render(wrapText(m.errMsg, m.contentWidth())), gutter))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.footerView("enter lookup · esc clear · ctrl+c quit"))

	return b.String()
}

func (m Model) loadingView() string {
	var b strings.Builder

	b.WriteString(m.headerView("Lyro"))
	b.WriteString("\n\n")
	b.WriteString(gutter)
	b.WriteString(m.spinner.View())
	b.WriteString(" Resolving song and lyrics…")
	b.WriteString("\n\n")
	b.WriteString(m.footerView("esc cancel · ctrl+c quit"))

	return b.String()
}

func (m Model) lyricsView() string {
	var b strings.Builder

	b.WriteString(m.songHeaderView())
	b.WriteString("\n")
	b.WriteString(indentBlock(m.viewport.View(), gutter))
	b.WriteString("\n")
	b.WriteString(m.readyFooterView())

	return b.String()
}

// readyFooterView renders either the expanded key help panel or the compact
// status line. The viewport height is derived from this output, so the footer
// always stays on screen.
func (m Model) readyFooterView() string {
	if m.showHelp {
		return m.helpView()
	}

	return m.footerView(fmt.Sprintf(
		"↑/↓ scroll · esc new search · q quit · ? help   %d%%",
		int(m.viewport.ScrollPercent()*100),
	))
}

func (m Model) errorView() string {
	var b strings.Builder

	b.WriteString(m.headerView("Lyro"))
	b.WriteString("\n\n")
	b.WriteString(indentBlock(errorStyle.Render(wrapText(m.errMsg, m.contentWidth())), gutter))
	b.WriteString("\n\n")
	b.WriteString(m.footerView("esc try another URL · q quit"))

	return b.String()
}

func (m Model) headerView(label string) string {
	return gutter + titleStyle.Render("♪ "+label)
}

func (m Model) songHeaderView() string {
	song := m.result.Song

	title := sanitizeLine(song.Title)
	if title == "" {
		title = "Unknown title"
	}

	meta := make([]string, 0, 3)
	if artist := sanitizeLine(song.Artist); artist != "" {
		meta = append(meta, artist)
	}
	if channel := sanitizeLine(song.Channel); channel != "" {
		meta = append(meta, channel)
	}
	if song.Duration > 0 {
		meta = append(meta, formatDuration(song.Duration))
	}

	var b strings.Builder
	b.WriteString(indentBlock(titleStyle.Render(wrapText(title, m.contentWidth())), gutter))
	b.WriteString("\n")

	if len(meta) > 0 {
		b.WriteString(indentBlock(
			mutedStyle.Render(wrapText(strings.Join(meta, " · "), m.contentWidth())),
			gutter,
		))
		b.WriteString("\n")
	}

	if source := sanitizeLine(m.result.Lyrics.Source); source != "" {
		b.WriteString(gutter + mutedStyle.Render("Source: "+source))
		b.WriteString("\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m Model) helpView() string {
	lines := []string{
		"↑/↓ or j/k scroll · pgup/pgdn page · home/end or g/G top/bottom",
		"esc new search · q quit · ctrl+c quit · ? close help",
	}

	var b strings.Builder
	for _, line := range lines {
		b.WriteString(indentBlock(mutedStyle.Render(wrapText(line, m.contentWidth())), gutter))
		b.WriteString("\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m Model) footerView(help string) string {
	return gutter + mutedStyle.Render(wrapText(help, m.contentWidth()))
}

// indentBlock prefixes every rendered line with the gutter used by the rest of
// the interface.
func indentBlock(block, prefix string) string {
	lines := strings.Split(block, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}

	return strings.Join(lines, "\n")
}
