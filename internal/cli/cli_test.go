package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/0x404Arch/lyro/internal/logging"
)

const testVideoID = "dQw4w9WgXcQ"

type commandResult struct {
	code   int
	stdout string
	stderr string
}

func run(t *testing.T, logLevel string, args ...string) commandResult {
	t.Helper()

	t.Setenv(logging.EnvLogLevel, logLevel)

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, &stdout, &stderr)

	return commandResult{
		code:   code,
		stdout: stdout.String(),
		stderr: stderr.String(),
	}
}

func TestRun(t *testing.T) {
	successStdout := "Video ID: " + testVideoID + "\n"

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr []string
		forbidden  []string
	}{
		{
			name:       "youtube watch URL",
			args:       []string{"https://www.youtube.com/watch?v=" + testVideoID},
			wantCode:   exitOK,
			wantStdout: successStdout,
		},
		{
			name:       "youtube music URL with tracking parameters",
			args:       []string{"https://music.youtube.com/watch?v=" + testVideoID + "&list=RD123&si=tracking-token"},
			wantCode:   exitOK,
			wantStdout: successStdout,
			forbidden:  []string{"tracking-token"},
		},
		{
			name:       "youtu.be short link",
			args:       []string{"https://youtu.be/" + testVideoID + "?si=track&t=42"},
			wantCode:   exitOK,
			wantStdout: successStdout,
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
			got := run(t, "", tt.args...)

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
		})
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
			for _, want := range []string{
				"Usage:",
				"lyro <youtube-music-url>",
				"lyro https://music.youtube.com/watch?v=" + testVideoID,
			} {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("help output does not contain %q:\n%s", want, got.stdout)
				}
			}
		})
	}
}

func TestRunLogsOperationalDetails(t *testing.T) {
	rawURL := "https://music.youtube.com/watch?v=" + testVideoID + "&si=tracking-token"
	got := run(t, "info", rawURL)

	if got.code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr %q)", got.code, exitOK, got.stderr)
	}
	if want := "Video ID: " + testVideoID + "\n"; got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
	for _, want := range []string{"video resolved", "video_id=" + testVideoID} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	for _, forbidden := range []string{rawURL, "tracking-token", "music.youtube.com"} {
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
	got := run(t, "verbose", "https://youtu.be/"+testVideoID)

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
}
