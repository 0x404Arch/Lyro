package youtube

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/0x404Arch/lyro/internal/domain"
)

const testVideoID = "dQw4w9WgXcQ"

type fakeRunner struct {
	stdout []byte
	stderr []byte
	err    error
	calls  int
	name   string
	args   []string
	ctx    context.Context
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	f.calls++
	f.ctx = ctx
	f.name = name
	f.args = append([]string(nil), args...)

	return f.stdout, f.stderr, f.err
}

type cancellingRunner struct {
	cancel context.CancelFunc
	calls  int
}

func (r *cancellingRunner) Run(context.Context, string, ...string) ([]byte, []byte, error) {
	r.calls++
	r.cancel()

	return nil, nil, errors.New("signal: killed")
}

type blockingRunner struct {
	calls int
}

func (r *blockingRunner) Run(ctx context.Context, _ string, _ ...string) ([]byte, []byte, error) {
	r.calls++
	<-ctx.Done()

	return nil, nil, errors.New("signal: killed")
}

func TestNewMetadataProviderDefaults(t *testing.T) {
	t.Parallel()

	provider := NewMetadataProvider()
	if provider.binary != defaultBinary {
		t.Errorf("binary = %q, want %q", provider.binary, defaultBinary)
	}
	if provider.timeout != defaultTimeout {
		t.Errorf("timeout = %v, want %v", provider.timeout, defaultTimeout)
	}
	if provider.runner == nil {
		t.Error("runner = nil, want an exec runner")
	}
}

func TestNewMetadataProviderFallbacks(t *testing.T) {
	t.Parallel()

	provider := newMetadataProvider("  ", 0, nil)
	if provider.binary != defaultBinary {
		t.Errorf("binary = %q, want %q", provider.binary, defaultBinary)
	}
	if provider.timeout != defaultTimeout {
		t.Errorf("timeout = %v, want %v", provider.timeout, defaultTimeout)
	}
	if provider.runner == nil {
		t.Error("runner = nil, want an exec runner")
	}
}

func TestSongSuccess(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{
		stdout: []byte(`{
			"id": "dQw4w9WgXcQ",
			"title": "  Test Title  ",
			"channel": "  Test Channel  ",
			"duration": 213.7
		}`),
	}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if err != nil {
		t.Fatalf("Song() unexpected error: %v", err)
	}

	want := domain.Song{
		VideoID:  domain.VideoID(testVideoID),
		Title:    "Test Title",
		Channel:  "Test Channel",
		Duration: 213*time.Second + 700*time.Millisecond,
	}
	if song != want {
		t.Errorf("Song() = %+v, want %+v", song, want)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls = %d, want 1", runner.calls)
	}
	if runner.name != "yt-dlp" {
		t.Errorf("runner name = %q, want yt-dlp", runner.name)
	}

	wantArgs := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"--dump-single-json",
		"--",
		"https://www.youtube.com/watch?v=" + testVideoID,
	}
	if !reflect.DeepEqual(runner.args, wantArgs) {
		t.Errorf("runner args = %q, want %q", runner.args, wantArgs)
	}

	if _, ok := runner.ctx.Deadline(); !ok {
		t.Error("runner received a context without a deadline")
	}
}

func TestSongChannelFallsBackToUploader(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{
		stdout: []byte(`{
			"id": "dQw4w9WgXcQ",
			"title": "Test Title",
			"uploader": "  Uploader Name  ",
			"duration": 1
		}`),
	}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if err != nil {
		t.Fatalf("Song() unexpected error: %v", err)
	}
	if song.Channel != "Uploader Name" {
		t.Errorf("Channel = %q, want Uploader Name", song.Channel)
	}
}

func TestSongEmptyIDDoesNotExecute(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	song, err := provider.Song(context.Background(), "")
	if !errors.Is(err, domain.ErrInvalidVideoID) {
		t.Fatalf("Song() error = %v, want errors.Is(..., domain.ErrInvalidVideoID)", err)
	}
	if song != (domain.Song{}) {
		t.Errorf("Song() = %+v on error, want zero value", song)
	}
	if runner.calls != 0 {
		t.Errorf("runner calls = %d, want 0", runner.calls)
	}
}

func TestSongDecodeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{`},
		{name: "missing id", body: `{"title":"Test","duration":1}`},
		{name: "mismatched id", body: `{"id":"other","title":"Test","duration":1}`},
		{name: "blank title", body: `{"id":"dQw4w9WgXcQ","title":"   ","duration":1}`},
		{name: "missing duration", body: `{"id":"dQw4w9WgXcQ","title":"Test"}`},
		{name: "null duration", body: `{"id":"dQw4w9WgXcQ","title":"Test","duration":null}`},
		{name: "negative duration", body: `{"id":"dQw4w9WgXcQ","title":"Test","duration":-1}`},
		{name: "overflowing duration", body: `{"id":"dQw4w9WgXcQ","title":"Test","duration":1e30}`},
		{name: "string duration", body: `{"id":"dQw4w9WgXcQ","title":"Test","duration":"213"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeRunner{stdout: []byte(tt.body)}
			provider := newMetadataProvider("yt-dlp", time.Second, runner)

			song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("Song() error = %v, want errors.Is(..., ErrInvalidResponse)", err)
			}
			if song != (domain.Song{}) {
				t.Errorf("Song() = %+v on error, want zero value", song)
			}
		})
	}
}

func TestSongProcessErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want error
	}{
		{
			name: "missing executable",
			err:  &exec.Error{Name: "yt-dlp", Err: exec.ErrNotFound},
			want: ErrExecutableNotFound,
		},
		{
			name: "missing executable path",
			err:  &fs.PathError{Op: "fork/exec", Path: "/missing/yt-dlp", Err: fs.ErrNotExist},
			want: ErrExecutableNotFound,
		},
		{
			name: "non-zero exit",
			err:  errors.New("exit status 1"),
			want: ErrExtractionFailed,
		},
		{
			name: "wait delay expired",
			err:  errors.New("exec: WaitDelay expired before I/O complete"),
			want: ErrExtractionFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeRunner{
				stdout: []byte(`{"id":"dQw4w9WgXcQ","title":"Test","duration":1}`),
				err:    tt.err,
			}
			provider := newMetadataProvider("yt-dlp", time.Second, runner)

			song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
			if !errors.Is(err, tt.want) {
				t.Fatalf("Song() error = %v, want errors.Is(..., %v)", err, tt.want)
			}
			if song != (domain.Song{}) {
				t.Errorf("Song() = %+v on error, want zero value", song)
			}
		})
	}
}

func TestSongContextCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := &cancellingRunner{cancel: cancel}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	song, err := provider.Song(ctx, domain.VideoID(testVideoID))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Song() error = %v, want errors.Is(..., context.Canceled)", err)
	}
	if song != (domain.Song{}) {
		t.Errorf("Song() = %+v on error, want zero value", song)
	}
	if runner.calls != 1 {
		t.Errorf("runner calls = %d, want 1", runner.calls)
	}
}

func TestSongTimeout(t *testing.T) {
	t.Parallel()

	runner := &blockingRunner{}
	provider := newMetadataProvider("yt-dlp", 10*time.Millisecond, runner)

	song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Song() error = %v, want errors.Is(..., context.DeadlineExceeded)", err)
	}
	if song != (domain.Song{}) {
		t.Errorf("Song() = %+v on error, want zero value", song)
	}
	if runner.calls != 1 {
		t.Errorf("runner calls = %d, want 1", runner.calls)
	}
}

func TestSongRejectsOversizedOutput(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{stdout: make([]byte, maxOutputBytes+1)}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	song, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("Song() error = %v, want errors.Is(..., ErrInvalidResponse)", err)
	}
	if song != (domain.Song{}) {
		t.Errorf("Song() = %+v on error, want zero value", song)
	}
}

func TestSongErrorsDoNotLeakStderrOrVideoID(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-token"

	runner := &fakeRunner{
		stderr: []byte("https://youtube.com/watch?v=" + testVideoID + "&token=" + secret),
		err:    errors.New("exit status 1"),
	}
	provider := newMetadataProvider("yt-dlp", time.Second, runner)

	_, err := provider.Song(context.Background(), domain.VideoID(testVideoID))
	if err == nil {
		t.Fatal("Song() error = nil, want error")
	}
	for _, forbidden := range []string{secret, testVideoID, "youtube.com", "token="} {
		if strings.Contains(err.Error(), forbidden) {
			t.Errorf("error leaks %q: %q", forbidden, err)
		}
	}
}

func TestParseDuration(t *testing.T) {
	t.Parallel()

	zero := 0.0
	fractional := 213.7
	negative := -1.0
	overflow := 1e30
	nan := math.NaN()
	inf := math.Inf(1)

	tests := []struct {
		name    string
		seconds *float64
		want    time.Duration
		wantErr bool
	}{
		{name: "nil", seconds: nil, wantErr: true},
		{name: "zero", seconds: &zero, want: 0},
		{name: "fractional", seconds: &fractional, want: 213*time.Second + 700*time.Millisecond},
		{name: "negative", seconds: &negative, wantErr: true},
		{name: "overflow", seconds: &overflow, wantErr: true},
		{name: "nan", seconds: &nan, wantErr: true},
		{name: "infinite", seconds: &inf, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseDuration(tt.seconds)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseDuration() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseDuration() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("parseDuration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExtractionArgsAreDeterministic(t *testing.T) {
	t.Parallel()

	got := extractionArgs(domain.VideoID(testVideoID))
	want := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"--dump-single-json",
		"--",
		"https://www.youtube.com/watch?v=" + testVideoID,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("extractionArgs() = %q, want %q", got, want)
	}
}

func TestFilterEnv(t *testing.T) {
	t.Parallel()

	environ := []string{
		"PATH=/usr/bin",
		"HOME=/home/user",
		"GENIUS_TOKEN=secret",
		"HTTPS_PROXY=http://proxy:8080",
		"https_proxy=http://proxy:8080",
		"LC_ALL=en_US.UTF-8",
		"RANDOM_SECRET=value",
		"NO_EQUALS",
	}

	got := filterEnv(environ)
	want := []string{
		"PATH=/usr/bin",
		"HOME=/home/user",
		"HTTPS_PROXY=http://proxy:8080",
		"https_proxy=http://proxy:8080",
		"LC_ALL=en_US.UTF-8",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("filterEnv() = %q, want %q", got, want)
	}
}

func TestBoundedBufferDiscardsOverflow(t *testing.T) {
	t.Parallel()

	var buffer boundedBuffer
	buffer.limit = 4

	n, err := buffer.Write([]byte("abcdef"))
	if err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	if n != 6 {
		t.Errorf("Write() n = %d, want 6", n)
	}
	if got := string(buffer.Bytes()); got != "abcd" {
		t.Errorf("Bytes() = %q, want abcd", got)
	}

	n, err = buffer.Write([]byte("gh"))
	if err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	if n != 2 {
		t.Errorf("Write() n = %d, want 2", n)
	}
	if got := string(buffer.Bytes()); got != "abcd" {
		t.Errorf("Bytes() = %q after overflow, want abcd", got)
	}
}
