package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// sanitizeLyrics removes terminal control characters from provider text while
// preserving the line breaks readers expect.
func sanitizeLyrics(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")

	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n':
			b.WriteByte('\n')
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
			// Drop C0, DEL and C1 controls, including ESC.
		default:
			b.WriteRune(r)
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// sanitizeLine flattens externally supplied metadata into one safe line.
func sanitizeLine(value string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return ' '
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}

		return r
	}, value))
}

// wrapText wraps text to width using word boundaries. Blank lines are
// preserved so section spacing in lyrics survives, and words wider than the
// terminal are broken rather than allowed to overflow.
func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		wrapped = append(wrapped, wrapLine(line, width)...)
	}

	return strings.Join(wrapped, "\n")
}

func wrapLine(line string, width int) []string {
	line = strings.TrimRight(line, " \t")
	if strings.TrimSpace(line) == "" {
		return []string{""}
	}

	words := strings.Fields(line)
	lines := make([]string, 0, len(words))
	current := ""

	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
	}

	for _, word := range words {
		for _, chunk := range splitLongWord(word, width) {
			if current == "" {
				current = chunk
				continue
			}
			if lipgloss.Width(current)+1+lipgloss.Width(chunk) <= width {
				current += " " + chunk
				continue
			}
			flush()
			current = chunk
		}
	}
	flush()

	if len(lines) == 0 {
		return []string{""}
	}

	return lines
}

// splitLongWord breaks a word that cannot fit on one line into width-sized
// chunks. Short words are returned unchanged.
func splitLongWord(word string, width int) []string {
	if width <= 0 || lipgloss.Width(word) <= width {
		return []string{word}
	}

	var (
		chunks []string
		b      strings.Builder
		used   int
	)

	for _, r := range word {
		runeWidth := lipgloss.Width(string(r))
		if used+runeWidth > width && b.Len() > 0 {
			chunks = append(chunks, b.String())
			b.Reset()
			used = 0
		}
		b.WriteRune(r)
		used += runeWidth
	}
	if b.Len() > 0 {
		chunks = append(chunks, b.String())
	}

	return chunks
}

// formatDuration renders a duration as m:ss under an hour and h:mm:ss at or
// over an hour. Negative values are treated as zero.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}

	total := int64(d / time.Second)
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
