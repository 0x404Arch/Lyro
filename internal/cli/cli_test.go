package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
	"github.com/0x404Arch/lyro/internal/logging"
)

const testVideoID = "dQw4w9WgXcQ"

const (
	defaultLyrics            = "First line\nSecond line"
	defaultResultOutput      = "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\nSource: genius\n\n" + defaultLyrics + "\n"
	defaultResultOutputNoSrc = "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n\n" + defaultLyrics + "\n"
)

type commandResult struct {
	code   int
	stdout string
	stderr string
}

type fakeLookup struct {
	result  application.LookupResult
	err     error
	calls   int
	lastURL string
	ctx     context.Context
}

func (f *fakeLookup) Lookup(ctx context.Context, rawURL string) (application.LookupResult, error) {
	f.calls++
	f.lastURL = rawURL
	f.ctx = ctx
	if f.err != nil {
		return application.LookupResult{}, f.err
	}

	return f.result, nil
}

type countingFactory struct {
	calls  int
	lookup SongLookup
	err    error
}

func (f *countingFactory) build() (SongLookup, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}

	return f.lookup, nil
}

type fakeTUI struct {
	calls   int
	lastURL string
	ctx     context.Context
	err     error
}

func (f *fakeTUI) Run(ctx context.Context, initialURL string) error {
	f.calls++
	f.lastURL = initialURL
	f.ctx = ctx

	return f.err
}

type tuiFactory struct {
	calls int
	tui   TUI
	err   error
}

func (f *tuiFactory) build() (TUI, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}

	return f.tui, nil
}

func defaultSong() domain.Song {
	return domain.Song{
		VideoID:  domain.VideoID(testVideoID),
		Title:    "Test Title",
		Channel:  "Test Channel",
		Duration: 3*time.Minute + 33*time.Second,
	}
}

func defaultResult() application.LookupResult {
	return application.LookupResult{
		Song:   defaultSong(),
		Lyrics: domain.Lyrics{Text: defaultLyrics, Source: "genius"},
	}
}

func factoryFor(lookup SongLookup) LookupFactory {
	return func() (SongLookup, error) { return lookup, nil }
}

func runCommand(t *testing.T, logLevel string, factory LookupFactory, args ...string) commandResult {
	t.Helper()

	t.Setenv(logging.EnvLogLevel, logLevel)

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, factory, &stdout, &stderr)

	return commandResult{
		code:   code,
		stdout: stdout.String(),
		stderr: stderr.String(),
	}
}

func run(t *testing.T, logLevel string, args ...string) commandResult {
	t.Helper()

	return runCommand(t, logLevel, factoryFor(&fakeLookup{result: defaultResult()}), args...)
}

func runWithOptions(t *testing.T, logLevel string, opts Options, args ...string) commandResult {
	t.Helper()

	t.Setenv(logging.EnvLogLevel, logLevel)

	var stdout, stderr bytes.Buffer
	code := RunWithOptions(context.Background(), args, opts, &stdout, &stderr)

	return commandResult{
		code:   code,
		stdout: stdout.String(),
		stderr: stderr.String(),
	}
}

func TestRun(t *testing.T) {
	successStdout := defaultResultOutput

	tests := []struct {
		name            string
		args            []string
		wantCode        int
		wantStdout      string
		wantStderr      []string
		forbidden       []string
		wantFactoryCall int
		wantLookupCalls int
	}{
		{
			name:            "youtube watch URL",
			args:            []string{"https://www.youtube.com/watch?v=" + testVideoID},
			wantCode:        exitOK,
			wantStdout:      successStdout,
			wantFactoryCall: 1,
			wantLookupCalls: 1,
		},
		{
			name:            "youtube music URL with tracking parameters",
			args:            []string{"https://music.youtube.com/watch?v=" + testVideoID + "&list=RD123&si=tracking-token"},
			wantCode:        exitOK,
			wantStdout:      successStdout,
			forbidden:       []string{"tracking-token"},
			wantFactoryCall: 1,
			wantLookupCalls: 1,
		},
		{
			name:            "youtu.be short link",
			args:            []string{"https://youtu.be/" + testVideoID + "?si=track&t=42"},
			wantCode:        exitOK,
			wantStdout:      successStdout,
			wantFactoryCall: 1,
			wantLookupCalls: 1,
		},
		{
			name:     "no arguments",
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: expected a YouTube or YouTube Music URL",
				"Run 'lyro --help' for usage.",
			},
		},
		{
			name:     "too many arguments",
			args:     []string{"https://youtu.be/" + testVideoID, "extra"},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: expected exactly one URL, got 2 arguments",
				"Run 'lyro --help' for usage.",
			},
			forbidden: []string{"https://youtu.be/"},
		},
		{
			name:     "malformed URL",
			args:     []string{"not-a-url"},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: invalid YouTube URL",
				"Run 'lyro --help' for usage.",
			},
			forbidden: []string{"not-a-url"},
		},
		{
			name:     "unsupported scheme",
			args:     []string{"ftp://youtube.com/watch?v=" + testVideoID},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: invalid YouTube URL",
			},
			forbidden: []string{"ftp://"},
		},
		{
			name:     "unsupported host",
			args:     []string{"https://example.com/watch?v=" + testVideoID},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: unsupported URL host; provide a YouTube or YouTube Music URL",
			},
			forbidden: []string{"example.com"},
		},
		{
			name:     "empty argument",
			args:     []string{""},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: invalid YouTube URL",
			},
		},
		{
			name:     "missing video ID",
			args:     []string{"https://www.youtube.com/watch"},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: the URL does not contain a video ID",
			},
		},
		{
			name:     "invalid video ID",
			args:     []string{"https://youtu.be/short"},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: the URL contains an invalid video ID",
			},
		},
		{
			name:     "unknown flag",
			args:     []string{"--bogus"},
			wantCode: exitUsage,
			wantStderr: []string{
				"Error: unknown flag: --bogus",
				"Run 'lyro --help' for usage.",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := &fakeLookup{result: defaultResult()}
			factory := &countingFactory{lookup: lookup}

			got := runCommand(t, "", factory.build, tt.args...)

			if got.code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stdout %q, stderr %q)", got.code, tt.wantCode, got.stdout, got.stderr)
			}
			if got.stdout != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", got.stdout, tt.wantStdout)
			}
			for _, want := range tt.wantStderr {
				if !strings.Contains(got.stderr, want) {
					t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
				}
			}
			if tt.wantCode == exitOK && got.stderr != "" {
				t.Errorf("successful command wrote to stderr at default log level: %q", got.stderr)
			}
			if tt.wantCode != exitOK && got.stdout != "" {
				t.Errorf("failing command wrote to stdout: %q", got.stdout)
			}
			for _, forbidden := range tt.forbidden {
				if strings.Contains(got.stdout+got.stderr, forbidden) {
					t.Errorf("output leaks %q: stdout %q, stderr %q", forbidden, got.stdout, got.stderr)
				}
			}
			if factory.calls != tt.wantFactoryCall {
				t.Errorf("factory calls = %d, want %d", factory.calls, tt.wantFactoryCall)
			}
			if lookup.calls != tt.wantLookupCalls {
				t.Errorf("lookup calls = %d, want %d", lookup.calls, tt.wantLookupCalls)
			}
			if tt.wantLookupCalls > 0 && lookup.lastURL != tt.args[0] {
				t.Errorf("lookup received URL %q, want %q", lookup.lastURL, tt.args[0])
			}
		})
	}
}

func TestRunLookupFactoryFailure(t *testing.T) {
	factory := &countingFactory{err: errors.New("configuration missing")}

	got := runCommand(t, "", factory.build, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitFailure, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	for _, want := range []string{"Error: lookup song: configuration missing"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	if strings.Contains(got.stderr, "Run 'lyro --help'") {
		t.Errorf("runtime failure pointed at usage: %q", got.stderr)
	}
}

func TestRunLookupFailures(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantMsg string
	}{
		{
			name:    "song not found",
			err:     errors.Join(errors.New("youtube song"), domain.ErrSongNotFound),
			wantMsg: "Error: no song found for that video",
		},
		{
			name:    "video unavailable",
			err:     errors.Join(errors.New("youtube song"), domain.ErrVideoUnavailable),
			wantMsg: "Error: video is unavailable",
		},
		{
			name:    "lyrics not found",
			err:     errors.Join(errors.New("genius lyrics"), domain.ErrLyricsNotFound),
			wantMsg: "Error: no lyrics found for that song",
		},
		{
			name:    "ambiguous match",
			err:     errors.Join(errors.New("genius lyrics"), domain.ErrAmbiguousSongMatch),
			wantMsg: "Error: multiple songs matched; refusing to guess",
		},
		{
			name:    "canceled",
			err:     errors.Join(errors.New("lookup song"), context.Canceled),
			wantMsg: "Error: song lookup canceled",
		},
		{
			name:    "deadline exceeded",
			err:     errors.Join(errors.New("lookup song"), context.DeadlineExceeded),
			wantMsg: "Error: song lookup timed out",
		},
		{
			name:    "provider failure passes through",
			err:     errors.New("genius lyrics: rate limited"),
			wantMsg: "Error: genius lyrics: rate limited",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := &fakeLookup{err: tt.err}

			got := runCommand(t, "", factoryFor(lookup), "https://youtu.be/"+testVideoID)

			if got.code != exitFailure {
				t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitFailure, got.stderr)
			}
			if got.stdout != "" {
				t.Errorf("stdout = %q, want empty", got.stdout)
			}
			if !strings.Contains(got.stderr, tt.wantMsg) {
				t.Errorf("stderr = %q, want it to contain %q", got.stderr, tt.wantMsg)
			}
			if strings.Contains(got.stderr, "Run 'lyro --help'") {
				t.Errorf("runtime failure pointed at usage: %q", got.stderr)
			}
			if lookup.calls != 1 {
				t.Errorf("lookup calls = %d, want 1", lookup.calls)
			}
		})
	}
}

func TestRunPrintsOptionalMetadata(t *testing.T) {
	tests := []struct {
		name string
		song domain.Song
		want string
	}{
		{
			name: "artist and album",
			song: func() domain.Song {
				song := defaultSong()
				song.Artist = "Test Artist"
				song.Album = "Test Album"
				return song
			}(),
			want: "Title: Test Title\nArtist: Test Artist\nAlbum: Test Album\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\nSource: genius\n\n" + defaultLyrics + "\n",
		},
		{
			name: "artist only",
			song: func() domain.Song {
				song := defaultSong()
				song.Artist = "Test Artist"
				return song
			}(),
			want: "Title: Test Title\nArtist: Test Artist\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\nSource: genius\n\n" + defaultLyrics + "\n",
		},
		{
			name: "blank optional fields are omitted",
			song: func() domain.Song {
				song := defaultSong()
				song.Artist = "   "
				song.Album = "\t"
				song.Channel = "  \n"
				return song
			}(),
			want: "Title: Test Title\nDuration: 3:33\nVideo ID: " + testVideoID + "\nSource: genius\n\n" + defaultLyrics + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := application.LookupResult{
				Song:   tt.song,
				Lyrics: domain.Lyrics{Text: defaultLyrics, Source: "genius"},
			}

			got := runCommand(t, "", factoryFor(&fakeLookup{result: result}), "https://youtu.be/"+testVideoID)

			if got.code != exitOK {
				t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
			}
			if got.stdout != tt.want {
				t.Errorf("stdout = %q, want %q", got.stdout, tt.want)
			}
		})
	}
}

func TestRunPrintsLyricsWithoutSource(t *testing.T) {
	result := application.LookupResult{
		Song:   defaultSong(),
		Lyrics: domain.Lyrics{Text: defaultLyrics},
	}

	got := runCommand(t, "", factoryFor(&fakeLookup{result: result}), "https://youtu.be/"+testVideoID)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if got.stdout != defaultResultOutputNoSrc {
		t.Errorf("stdout = %q, want %q", got.stdout, defaultResultOutputNoSrc)
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "zero", d: 0, want: "0:00"},
		{name: "one second", d: time.Second, want: "0:01"},
		{name: "under a minute", d: 59 * time.Second, want: "0:59"},
		{name: "whole minute", d: time.Minute, want: "1:00"},
		{name: "minutes and seconds", d: 3*time.Minute + 33*time.Second, want: "3:33"},
		{name: "just under an hour", d: 59*time.Minute + 59*time.Second, want: "59:59"},
		{name: "whole hour", d: time.Hour, want: "1:00:00"},
		{name: "hour minute second", d: time.Hour + 2*time.Minute + 10*time.Second, want: "1:02:10"},
		{name: "over a day", d: 25*time.Hour + time.Minute + 2*time.Second, want: "25:01:02"},
		{name: "negative", d: -time.Minute, want: "0:00"},
		{name: "sub-second truncation", d: 3*time.Minute + 33*time.Second + 900*time.Millisecond, want: "3:33"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatDuration(tt.d); got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestRunPassesContextToLookup(t *testing.T) {
	type ctxKey struct{}

	t.Setenv(logging.EnvLogLevel, "")

	lookup := &fakeLookup{result: defaultResult()}
	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")

	var stdout, stderr bytes.Buffer
	code := Run(ctx, []string{"https://youtu.be/" + testVideoID}, factoryFor(lookup), &stdout, &stderr)

	if code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if lookup.ctx != ctx {
		t.Fatalf("lookup received a different context")
	}
	if got := lookup.ctx.Value(ctxKey{}); got != "marker" {
		t.Fatalf("lookup context value = %v, want marker", got)
	}
}

func TestRunMissingFactory(t *testing.T) {
	t.Setenv(logging.EnvLogLevel, "")

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"https://youtu.be/" + testVideoID}, nil, &stdout, &stderr)

	if code != exitFailure {
		t.Fatalf("exit code = %d, want %d", code, exitFailure)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "lookup factory is not configured") {
		t.Errorf("stderr = %q, want it to mention the missing factory", stderr.String())
	}
}

func TestRunFactoryReturnsNilLookup(t *testing.T) {
	factory := func() (SongLookup, error) { return nil, nil }

	got := runCommand(t, "", factory, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d", got.code, exitFailure)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	if !strings.Contains(got.stderr, "lookup factory returned no lookup") {
		t.Errorf("stderr = %q, want it to mention the nil lookup", got.stderr)
	}
}

func TestRunWithOptionsLaunchesTUIWithNoURL(t *testing.T) {
	ui := &fakeTUI{}
	factory := &tuiFactory{tui: ui}
	lookupFactory := &countingFactory{lookup: &fakeLookup{result: defaultResult()}}

	got := runWithOptions(t, "", Options{
		Lookup:      lookupFactory.build,
		NewTUI:      factory.build,
		Interactive: true,
	})

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty for interactive output", got.stdout)
	}
	if factory.calls != 1 {
		t.Errorf("TUI factory calls = %d, want 1", factory.calls)
	}
	if ui.calls != 1 {
		t.Errorf("TUI Run calls = %d, want 1", ui.calls)
	}
	if ui.lastURL != "" {
		t.Errorf("TUI initial URL = %q, want empty", ui.lastURL)
	}
	if lookupFactory.calls != 0 {
		t.Errorf("lookup factory calls = %d, want 0; the TUI owns lookup construction", lookupFactory.calls)
	}
}

func TestRunWithOptionsLaunchesTUIWithURL(t *testing.T) {
	rawURL := "https://music.youtube.com/watch?v=" + testVideoID + "&si=tracking-token"
	ui := &fakeTUI{}
	factory := &tuiFactory{tui: ui}
	lookupFactory := &countingFactory{lookup: &fakeLookup{result: defaultResult()}}

	got := runWithOptions(t, "", Options{
		Lookup:      lookupFactory.build,
		NewTUI:      factory.build,
		Interactive: true,
	}, rawURL)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if ui.lastURL != rawURL {
		t.Errorf("TUI initial URL = %q, want %q", ui.lastURL, rawURL)
	}
	if lookupFactory.calls != 0 {
		t.Errorf("lookup factory calls = %d, want 0", lookupFactory.calls)
	}
	for _, forbidden := range []string{rawURL, "tracking-token"} {
		if strings.Contains(got.stdout+got.stderr, forbidden) {
			t.Errorf("interactive launch leaked %q: stdout %q, stderr %q", forbidden, got.stdout, got.stderr)
		}
	}
}

func TestRunWithOptionsNoURLWithoutTUI(t *testing.T) {
	ui := &fakeTUI{}
	factory := &tuiFactory{tui: ui}

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(&fakeLookup{result: defaultResult()}),
		NewTUI:      factory.build,
		Interactive: false,
	})

	if got.code != exitUsage {
		t.Fatalf("exit code = %d, want %d", got.code, exitUsage)
	}
	if !strings.Contains(got.stderr, "expected a YouTube or YouTube Music URL") {
		t.Errorf("stderr = %q, want a usage message", got.stderr)
	}
	if factory.calls != 0 || ui.calls != 0 {
		t.Errorf("TUI was launched without an interactive terminal")
	}
}

func TestRunWithOptionsNoTUIFlagFallsBackToPlainText(t *testing.T) {
	ui := &fakeTUI{}
	tuiFactory := &tuiFactory{tui: ui}
	lookup := &fakeLookup{result: defaultResult()}

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(lookup),
		NewTUI:      tuiFactory.build,
		Interactive: true,
	}, "--no-tui", "https://youtu.be/"+testVideoID)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if got.stdout != defaultResultOutput {
		t.Errorf("stdout = %q, want %q", got.stdout, defaultResultOutput)
	}
	if tuiFactory.calls != 0 || ui.calls != 0 {
		t.Errorf("TUI launched despite --no-tui")
	}
	if lookup.calls != 1 {
		t.Errorf("lookup calls = %d, want 1", lookup.calls)
	}
}

func TestRunWithOptionsInvalidURLDoesNotLaunchTUI(t *testing.T) {
	ui := &fakeTUI{}
	factory := &tuiFactory{tui: ui}

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(&fakeLookup{result: defaultResult()}),
		NewTUI:      factory.build,
		Interactive: true,
	}, "not-a-url")

	if got.code != exitUsage {
		t.Fatalf("exit code = %d, want %d", got.code, exitUsage)
	}
	if !strings.Contains(got.stderr, "Error: invalid YouTube URL") {
		t.Errorf("stderr = %q, want a URL usage error", got.stderr)
	}
	if factory.calls != 0 || ui.calls != 0 {
		t.Errorf("TUI launched for an invalid URL")
	}
}

func TestRunWithOptionsTUIFactoryFailure(t *testing.T) {
	factory := &tuiFactory{err: errors.New("configuration missing")}

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(&fakeLookup{result: defaultResult()}),
		NewTUI:      factory.build,
		Interactive: true,
	}, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d", got.code, exitFailure)
	}
	if !strings.Contains(got.stderr, "Error: open tui: configuration missing") {
		t.Errorf("stderr = %q, want the TUI factory failure", got.stderr)
	}
}

func TestRunWithOptionsTUIError(t *testing.T) {
	factory := &tuiFactory{tui: &fakeTUI{err: errors.New("terminal unavailable")}}

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(&fakeLookup{result: defaultResult()}),
		NewTUI:      factory.build,
		Interactive: true,
	}, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d", got.code, exitFailure)
	}
	if !strings.Contains(got.stderr, "Error: open tui: terminal unavailable") {
		t.Errorf("stderr = %q, want the TUI runtime failure", got.stderr)
	}
}

func TestRunWithOptionsTUIFactoryReturnsNil(t *testing.T) {
	factory := func() (TUI, error) { return nil, nil }

	got := runWithOptions(t, "", Options{
		Lookup:      factoryFor(&fakeLookup{result: defaultResult()}),
		NewTUI:      factory,
		Interactive: true,
	}, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d", got.code, exitFailure)
	}
	if !strings.Contains(got.stderr, "tui factory returned no tui") {
		t.Errorf("stderr = %q, want the nil TUI error", got.stderr)
	}
}

func TestRunHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			got := run(t, "", flag)

			if got.code != exitOK {
				t.Errorf("exit code = %d, want %d", got.code, exitOK)
			}
			if got.stderr != "" {
				t.Errorf("help wrote to stderr: %q", got.stderr)
			}
			help := strings.Join(strings.Fields(got.stdout), " ")
			for _, want := range []string{
				"Usage:",
				"lyro [youtube-music-url]",
				"lyro https://music.youtube.com/watch?v=" + testVideoID,
				"interactive URL prompt",
				"--no-tui",
				"YouTube metadata provider",
				"Genius",
				"lyrics",
			} {
				if !strings.Contains(help, want) {
					t.Errorf("help output does not contain %q:\n%s", want, got.stdout)
				}
			}
		})
	}
}

func TestWriteSongSanitizesControlCharacters(t *testing.T) {
	t.Parallel()

	song := defaultSong()
	song.Title = "Title\x1b[31m Red"
	song.Artist = "Artist\x00 Name"
	song.Album = "Album\tName"
	song.Channel = "Channel\r\nNext"

	var stdout bytes.Buffer
	if err := writeSong(&stdout, song); err != nil {
		t.Fatalf("writeSong() unexpected error: %v", err)
	}

	got := stdout.String()
	for _, forbidden := range []string{"\x1b", "\x00", "\r", "\n\n"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("writeSong() output contains control sequence %q: %q", forbidden, got)
		}
	}

	want := "Title: Title[31m Red\nArtist: Artist Name\nAlbum: Album Name\nChannel: Channel  Next\nDuration: 3:33\nVideo ID: " + testVideoID + "\n"
	if got != want {
		t.Errorf("writeSong() = %q, want %q", got, want)
	}
}

func TestWriteResultSanitizesLyricsControls(t *testing.T) {
	t.Parallel()

	result := application.LookupResult{
		Song: defaultSong(),
		Lyrics: domain.Lyrics{
			Text:   "Title\x1b[31m\nSecond\x00 line\r\n\n\nThird\tline",
			Source: "genius",
		},
	}

	var stdout bytes.Buffer
	if err := writeResult(&stdout, result); err != nil {
		t.Fatalf("writeResult() unexpected error: %v", err)
	}

	got := stdout.String()
	for _, forbidden := range []string{"\x1b", "\x00", "\r"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("writeResult() output contains control sequence %q: %q", forbidden, got)
		}
	}

	want := "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID +
		"\nSource: genius\n\nTitle[31m\nSecond line\n\n\nThird line\n"
	if got != want {
		t.Errorf("writeResult() = %q, want %q", got, want)
	}
}

func TestWriteResultSkipsEmptyLyrics(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	if err := writeResult(&stdout, application.LookupResult{Song: defaultSong()}); err != nil {
		t.Fatalf("writeResult() unexpected error: %v", err)
	}

	want := "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n"
	if stdout.String() != want {
		t.Errorf("writeResult() = %q, want %q", stdout.String(), want)
	}
}

func TestRunLogsOperationalDetails(t *testing.T) {
	rawURL := "https://music.youtube.com/watch?v=" + testVideoID + "&si=tracking-token"
	lookup := &fakeLookup{result: defaultResult()}
	got := runCommand(t, "info", factoryFor(lookup), rawURL)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if got.stdout != defaultResultOutput {
		t.Errorf("stdout = %q, want %q", got.stdout, defaultResultOutput)
	}
	for _, want := range []string{"song resolved", "video_id=" + testVideoID, "lyrics retrieved", "source=genius"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	for _, forbidden := range []string{rawURL, "tracking-token", "music.youtube.com", "Test Title", "First line"} {
		if strings.Contains(got.stderr, forbidden) {
			t.Errorf("logs leak %q: %q", forbidden, got.stderr)
		}
	}
}

func TestRunDebugLogsLifecycle(t *testing.T) {
	got := run(t, "debug", "https://youtu.be/"+testVideoID)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	for _, want := range []string{"level=DEBUG", "command finished"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
}

func TestRunDebugLogsFailureWithoutLeakingURL(t *testing.T) {
	rawURL := "https://example.com/watch?v=" + testVideoID
	got := run(t, "debug", rawURL)

	if got.code != exitUsage {
		t.Fatalf("exit code = %d, want %d", got.code, exitUsage)
	}
	if !strings.Contains(got.stderr, "command failed") {
		t.Errorf("stderr = %q, want it to contain %q", got.stderr, "command failed")
	}
	for _, forbidden := range []string{rawURL, "example.com"} {
		if strings.Contains(got.stderr, forbidden) {
			t.Errorf("logs leak %q: %q", forbidden, got.stderr)
		}
	}
}

func TestRunInvalidLogLevel(t *testing.T) {
	factory := &countingFactory{lookup: &fakeLookup{result: defaultResult()}}
	got := runCommand(t, "verbose", factory.build, "https://youtu.be/"+testVideoID)

	if got.code != exitUsage {
		t.Errorf("exit code = %d, want %d", got.code, exitUsage)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	for _, want := range []string{"Error: invalid LYRO_LOG_LEVEL", "debug, info, warn, and error"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	if factory.calls != 0 {
		t.Errorf("factory calls = %d, want 0 when logging configuration is invalid", factory.calls)
	}
}
