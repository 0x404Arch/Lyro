package tui

import (
	"strings"
	"testing"
	"time"
)

func TestWrapText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{
			name:  "short line",
			text:  "hello world",
			width: 40,
			want:  "hello world",
		},
		{
			name:  "wraps on words",
			text:  "one two three four",
			width: 9,
			want:  "one two\nthree\nfour",
		},
		{
			name:  "preserves blank lines",
			text:  "first\n\nsecond",
			width: 40,
			want:  "first\n\nsecond",
		},
		{
			name:  "breaks a long word",
			text:  "abcdefghij",
			width: 4,
			want:  "abcd\nefgh\nij",
		},
		{
			name:  "trims trailing spaces",
			text:  "line with trailing   \nnext",
			width: 40,
			want:  "line with trailing\nnext",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := wrapText(tt.text, tt.width); got != tt.want {
				t.Errorf("wrapText(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
			}
		})
	}
}

func TestSanitizeLyrics(t *testing.T) {
	t.Parallel()

	input := "line one\r\nline\ttwo\x1b[31m\n\x00end\r"
	want := "line one\nline two[31m\nend"

	if got := sanitizeLyrics(input); got != want {
		t.Errorf("sanitizeLyrics() = %q, want %q", got, want)
	}
}

func TestSanitizeLine(t *testing.T) {
	t.Parallel()

	input := "  Title\nwith\tcontrols\x00  "
	want := "Title with controls"

	if got := sanitizeLine(input); got != want {
		t.Errorf("sanitizeLine() = %q, want %q", got, want)
	}
}

func TestFormatDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "zero", d: 0, want: "0:00"},
		{name: "seconds", d: 33 * time.Second, want: "0:33"},
		{name: "minutes", d: 3*time.Minute + 33*time.Second, want: "3:33"},
		{name: "hour", d: time.Hour + 2*time.Minute + 10*time.Second, want: "1:02:10"},
		{name: "negative", d: -time.Minute, want: "0:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := formatDuration(tt.d); got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestSanitizeLyricsPreservesReadableText(t *testing.T) {
	t.Parallel()

	lyrics := "First line\n\nSecond line with Ünicode"
	if got := sanitizeLyrics(lyrics); got != lyrics {
		t.Errorf("sanitizeLyrics() changed readable lyrics: %q", got)
	}
	if strings.Contains(sanitizeLyrics("bad\x1btext"), "\x1b") {
		t.Error("sanitizeLyrics() left an escape sequence")
	}
}
