package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
	"github.com/0x404Arch/lyro/internal/logging"
)

const testVideoID = "dQw4w9WgXcQ"

type commandResult struct {
	code   int
	stdout string
	stderr string
}

type fakeResolver struct {
	song    domain.Song
	err     error
	calls   int
	lastURL string
	ctx     context.Context
}

func (f *fakeResolver) Resolve(ctx context.Context, rawURL string) (domain.Song, error) {
	f.calls++
	f.lastURL = rawURL
	f.ctx = ctx
	if f.err != nil {
		return domain.Song{}, f.err
	}

	return f.song, nil
}

type countingFactory struct {
	calls    int
	resolver SongResolver
	err      error
}

func (f *countingFactory) build() (SongResolver, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}

	return f.resolver, nil
}

func defaultSong() domain.Song {
	return domain.Song{
		VideoID:  domain.VideoID(testVideoID),
		Title:    "Test Title",
		Channel:  "Test Channel",
		Duration: 3*time.Minute + 33*time.Second,
	}
}

func factoryFor(resolver SongResolver) ResolverFactory {
	return func() (SongResolver, error) { return resolver, nil }
}

func runCommand(t *testing.T, logLevel string, factory ResolverFactory, args ...string) commandResult {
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

	return runCommand(t, logLevel, factoryFor(&fakeResolver{song: defaultSong()}), args...)
}

func TestRun(t *testing.T) {
	successStdout := "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n"

	tests := []struct {
		name              string
		args              []string
		wantCode          int
		wantStdout        string
		wantStderr        []string
		forbidden         []string
		wantFactoryCalls  int
		wantResolverCalls int
	}{
		{
			name:              "youtube watch URL",
			args:              []string{"https://www.youtube.com/watch?v=" + testVideoID},
			wantCode:          exitOK,
			wantStdout:        successStdout,
			wantFactoryCalls:  1,
			wantResolverCalls: 1,
		},
		{
			name:              "youtube music URL with tracking parameters",
			args:              []string{"https://music.youtube.com/watch?v=" + testVideoID + "&list=RD123&si=tracking-token"},
			wantCode:          exitOK,
			wantStdout:        successStdout,
			forbidden:         []string{"tracking-token"},
			wantFactoryCalls:  1,
			wantResolverCalls: 1,
		},
		{
			name:              "youtu.be short link",
			args:              []string{"https://youtu.be/" + testVideoID + "?si=track&t=42"},
			wantCode:          exitOK,
			wantStdout:        successStdout,
			wantFactoryCalls:  1,
			wantResolverCalls: 1,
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
			resolver := &fakeResolver{song: defaultSong()}
			factory := &countingFactory{resolver: resolver}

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
			if factory.calls != tt.wantFactoryCalls {
				t.Errorf("factory calls = %d, want %d", factory.calls, tt.wantFactoryCalls)
			}
			if resolver.calls != tt.wantResolverCalls {
				t.Errorf("resolver calls = %d, want %d", resolver.calls, tt.wantResolverCalls)
			}
			if tt.wantResolverCalls > 0 && resolver.lastURL != tt.args[0] {
				t.Errorf("resolver received URL %q, want %q", resolver.lastURL, tt.args[0])
			}
		})
	}
}

func TestRunResolverFactoryFailure(t *testing.T) {
	factory := &countingFactory{err: errors.New("configuration missing")}

	got := runCommand(t, "", factory.build, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitFailure, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	for _, want := range []string{"Error: resolve song: configuration missing"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	if strings.Contains(got.stderr, "Run 'lyro --help'") {
		t.Errorf("runtime failure pointed at usage: %q", got.stderr)
	}
}

func TestRunResolverFailures(t *testing.T) {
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
			name:    "canceled",
			err:     errors.Join(errors.New("resolve song"), context.Canceled),
			wantMsg: "Error: song resolution canceled",
		},
		{
			name:    "deadline exceeded",
			err:     errors.Join(errors.New("resolve song"), context.DeadlineExceeded),
			wantMsg: "Error: song resolution timed out",
		},
		{
			name:    "provider failure passes through",
			err:     errors.New("youtube song: rate limited"),
			wantMsg: "Error: youtube song: rate limited",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := &fakeResolver{err: tt.err}

			got := runCommand(t, "", factoryFor(resolver), "https://youtu.be/"+testVideoID)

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
			if resolver.calls != 1 {
				t.Errorf("resolver calls = %d, want 1", resolver.calls)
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
			want: "Title: Test Title\nArtist: Test Artist\nAlbum: Test Album\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n",
		},
		{
			name: "artist only",
			song: func() domain.Song {
				song := defaultSong()
				song.Artist = "Test Artist"
				return song
			}(),
			want: "Title: Test Title\nArtist: Test Artist\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n",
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
			want: "Title: Test Title\nDuration: 3:33\nVideo ID: " + testVideoID + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runCommand(t, "", factoryFor(&fakeResolver{song: tt.song}), "https://youtu.be/"+testVideoID)

			if got.code != exitOK {
				t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
			}
			if got.stdout != tt.want {
				t.Errorf("stdout = %q, want %q", got.stdout, tt.want)
			}
		})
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

func TestRunPassesContextToResolver(t *testing.T) {
	type ctxKey struct{}

	t.Setenv(logging.EnvLogLevel, "")

	resolver := &fakeResolver{song: defaultSong()}
	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")

	var stdout, stderr bytes.Buffer
	code := Run(ctx, []string{"https://youtu.be/" + testVideoID}, factoryFor(resolver), &stdout, &stderr)

	if code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitOK, stderr.String())
	}
	if resolver.ctx != ctx {
		t.Fatalf("resolver received a different context")
	}
	if got := resolver.ctx.Value(ctxKey{}); got != "marker" {
		t.Fatalf("resolver context value = %v, want marker", got)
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
	if !strings.Contains(stderr.String(), "resolver factory is not configured") {
		t.Errorf("stderr = %q, want it to mention the missing factory", stderr.String())
	}
}

func TestRunFactoryReturnsNilResolver(t *testing.T) {
	factory := func() (SongResolver, error) { return nil, nil }

	got := runCommand(t, "", factory, "https://youtu.be/"+testVideoID)

	if got.code != exitFailure {
		t.Fatalf("exit code = %d, want %d", got.code, exitFailure)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	if !strings.Contains(got.stderr, "resolver factory returned no resolver") {
		t.Errorf("stderr = %q, want it to mention the nil resolver", got.stderr)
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
				"lyro <youtube-music-url>",
				"lyro https://music.youtube.com/watch?v=" + testVideoID,
				"yt-dlp",
				"Lyrics lookup arrives in a later milestone",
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

func TestRunLogsOperationalDetails(t *testing.T) {
	rawURL := "https://music.youtube.com/watch?v=" + testVideoID + "&si=tracking-token"
	resolver := &fakeResolver{song: defaultSong()}
	got := runCommand(t, "info", factoryFor(resolver), rawURL)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if want := "Title: Test Title\nChannel: Test Channel\nDuration: 3:33\nVideo ID: " + testVideoID + "\n"; got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
	for _, want := range []string{"song resolved", "video_id=" + testVideoID} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	for _, forbidden := range []string{rawURL, "tracking-token", "music.youtube.com", "Test Title"} {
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
	factory := &countingFactory{resolver: &fakeResolver{song: defaultSong()}}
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
