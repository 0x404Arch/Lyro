package domain

import (
	"errors"
	"strings"
	"testing"
)

const (
	validVideoID = "dQw4w9WgXcQ"
	longVideoID  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"
)

func TestParseVideoURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    VideoID
		wantErr error
	}{
		{
			name:  "standard watch URL",
			input: "https://www.youtube.com/watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "host without www",
			input: "https://youtube.com/watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "mobile host",
			input: "https://m.youtube.com/watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "music host with tracking parameters",
			input: "https://music.youtube.com/watch?v=" + validVideoID + "&list=RD123&index=2&si=abc",
			want:  VideoID(validVideoID),
		},
		{
			name:  "short link with query and fragment",
			input: "https://youtu.be/" + validVideoID + "?si=track&t=42#frag",
			want:  VideoID(validVideoID),
		},
		{
			name:  "shorts URL",
			input: "https://www.youtube.com/shorts/" + validVideoID + "?feature=share",
			want:  VideoID(validVideoID),
		},
		{
			name:  "shorts URL with trailing slash",
			input: "https://youtube.com/shorts/" + validVideoID + "/",
			want:  VideoID(validVideoID),
		},
		{
			name:  "mobile shorts URL",
			input: "https://m.youtube.com/shorts/" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "uppercase scheme and host",
			input: "HTTPS://WWW.YOUTUBE.COM/watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "host with trailing dot",
			input: "https://youtube.com./watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "watch URL with trailing slash",
			input: "https://youtube.com/watch/?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "short link with trailing slash",
			input: "https://youtu.be/" + validVideoID + "/",
			want:  VideoID(validVideoID),
		},
		{
			name:  "extra tracking parameters",
			input: "https://youtube.com/watch?v=" + validVideoID + "&utm_source=x",
			want:  VideoID(validVideoID),
		},
		{
			name:  "percent-encoded video ID",
			input: "https://youtube.com/watch?v=%64Qw4w9WgXcQ",
			want:  VideoID(validVideoID),
		},
		{
			name:  "surrounding whitespace",
			input: "  https://youtube.com/watch?v=" + validVideoID + "\n",
			want:  VideoID(validVideoID),
		},
		{
			name:  "http scheme",
			input: "http://youtube.com/watch?v=" + validVideoID,
			want:  VideoID(validVideoID),
		},
		{
			name:  "twelve character video ID",
			input: "https://youtube.com/watch?v=" + validVideoID + "x",
			want:  VideoID(validVideoID + "x"),
		},
		{
			name:  "sixty-four character video ID",
			input: "https://youtube.com/watch?v=" + longVideoID,
			want:  VideoID(longVideoID),
		},

		{
			name:    "empty input",
			input:   "",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "whitespace only",
			input:   "   \n",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "not a URL",
			input:   "not a url",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "invalid port",
			input:   "https://youtube.com:abc/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "opaque URL",
			input:   "https:youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "missing host",
			input:   "https:/youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "encoded path separator",
			input:   "https://youtube.com/watch%2F?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "encoded shorts path separator",
			input:   "https://youtube.com/shorts%2F" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "scheme-less URL",
			input:   "youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "protocol-relative URL",
			input:   "//www.youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "unsupported scheme",
			input:   "ftp://youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "javascript scheme",
			input:   "javascript:alert(1)",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "credentials in URL",
			input:   "https://user:pass@youtube.com/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "host disguised with userinfo",
			input:   "https://youtube.com@evil.tld/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "explicit port 443",
			input:   "https://youtube.com:443/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "explicit port 8080",
			input:   "https://youtube.com:8080/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "empty port",
			input:   "https://youtube.com:/watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "embed path",
			input:   "https://youtube.com/embed/" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "live path",
			input:   "https://youtube.com/live/" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "path traversal",
			input:   "https://youtube.com/watch/../watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "double slash path",
			input:   "https://youtube.com//watch?v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "playlist-only URL",
			input:   "https://youtube.com/playlist?list=PL123",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "duplicate video IDs",
			input:   "https://youtube.com/watch?v=" + validVideoID + "&v=" + validVideoID,
			wantErr: ErrInvalidURL,
		},
		{
			name:    "duplicate with empty video ID",
			input:   "https://youtube.com/watch?v=" + validVideoID + "&v=",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "semicolon query separator",
			input:   "https://youtube.com/watch?v=" + validVideoID + ";foo=bar",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "shorts with extra trailing slash",
			input:   "https://youtube.com/shorts///",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "shorts with extra segment",
			input:   "https://youtube.com/shorts/" + validVideoID + "/extra",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "short link with extra segment",
			input:   "https://youtu.be/" + validVideoID + "/extra",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "music shorts path",
			input:   "https://music.youtube.com/shorts/" + validVideoID,
			wantErr: ErrInvalidURL,
		},

		{
			name:    "deceptive host suffix",
			input:   "https://youtube.com.evil.tld/watch?v=" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "deceptive host prefix",
			input:   "https://evilyoutube.com/watch?v=" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "youtube path on unrelated host",
			input:   "https://evil.tld/youtube.com/watch?v=" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "www short-link host",
			input:   "https://www.youtu.be/" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "youtube-nocookie host",
			input:   "https://www.youtube-nocookie.com/embed/" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "nested music subdomain",
			input:   "https://www.music.youtube.com/watch?v=" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},
		{
			name:    "homograph host",
			input:   "https://youtub\u0435.com/watch?v=" + validVideoID,
			wantErr: ErrUnsupportedHost,
		},

		{
			name:    "watch URL without query",
			input:   "https://youtube.com/watch",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "watch URL with empty video ID",
			input:   "https://youtube.com/watch?v=",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "uppercase V parameter",
			input:   "https://youtube.com/watch?V=" + validVideoID,
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "watch URL with list only",
			input:   "https://youtube.com/watch?list=PL123",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "shorts without video ID",
			input:   "https://youtube.com/shorts/",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "shorts with empty segment",
			input:   "https://youtube.com/shorts//",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "shorts without trailing slash",
			input:   "https://youtube.com/shorts",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "short link without video ID",
			input:   "https://youtu.be/",
			wantErr: ErrMissingVideoID,
		},
		{
			name:    "short link without path",
			input:   "https://youtu.be",
			wantErr: ErrMissingVideoID,
		},

		{
			name:    "short video ID",
			input:   "https://youtube.com/watch?v=short",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "ten character video ID",
			input:   "https://youtube.com/watch?v=dQw4w9WgXc",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "sixty-five character video ID",
			input:   "https://youtube.com/watch?v=" + longVideoID + "a",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "video ID with dots",
			input:   "https://youtube.com/watch?v=abc.def.ghi",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "video ID with equals sign",
			input:   "https://youtube.com/watch?v=abc=",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "video ID with plus",
			input:   "https://youtube.com/watch?v=dQw4w9WgXc+Q",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "video ID with null byte",
			input:   "https://youtube.com/watch?v=dQw4w9WgXc%00",
			wantErr: ErrInvalidVideoID,
		},
		{
			name:    "short link with watch path",
			input:   "https://youtu.be/watch?v=" + validVideoID,
			wantErr: ErrInvalidVideoID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseVideoURL(tt.input)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ParseVideoURL(%q) error = %v, want errors.Is(..., %v)", tt.input, err, tt.wantErr)
				}
				if got != "" {
					t.Fatalf("ParseVideoURL(%q) = %q on error, want empty ID", tt.input, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseVideoURL(%q) unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseVideoURL(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseVideoURLErrorDoesNotLeakQuery(t *testing.T) {
	t.Parallel()

	_, err := ParseVideoURL("https://evil.tld/watch?v=" + validVideoID + "&token=supersecret")
	if !errors.Is(err, ErrUnsupportedHost) {
		t.Fatalf("error = %v, want ErrUnsupportedHost", err)
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("error leaks query secret: %q", err)
	}
}

func TestParseVideoURLErrorDoesNotEchoVideoID(t *testing.T) {
	t.Parallel()

	_, err := ParseVideoURL("https://youtube.com/watch?v=%20SECRETVALUE")
	if !errors.Is(err, ErrInvalidVideoID) {
		t.Fatalf("error = %v, want ErrInvalidVideoID", err)
	}
	if strings.Contains(err.Error(), "SECRETVALUE") {
		t.Fatalf("error echoes query-derived video ID: %q", err)
	}
}

func TestParseVideoURLErrorDoesNotEchoPath(t *testing.T) {
	t.Parallel()

	_, err := ParseVideoURL("https://youtube.com/secret-path")
	if !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("error = %v, want ErrInvalidURL", err)
	}
	if strings.Contains(err.Error(), "secret-path") {
		t.Fatalf("error echoes path: %q", err)
	}
}

func TestVideoIDString(t *testing.T) {
	t.Parallel()

	if got := VideoID(validVideoID).String(); got != validVideoID {
		t.Fatalf("VideoID.String() = %q, want %q", got, validVideoID)
	}
}

func FuzzParseVideoURL(f *testing.F) {
	seeds := []string{
		"",
		"not a url",
		"https://youtube.com/watch?v=" + validVideoID,
		"https://music.youtube.com/watch?v=" + validVideoID,
		"https://youtu.be/" + validVideoID,
		"https://youtube.com/shorts/" + validVideoID,
		"https://youtube.com/watch?v=short",
		"https://youtube.com.evil.tld/watch?v=" + validVideoID,
		"https://youtube.com/watch?v=" + validVideoID + "&v=" + validVideoID,
		"https://user:pass@youtube.com/watch?v=" + validVideoID,
		"https://youtube.com:443/watch?v=" + validVideoID,
		"https:youtube.com/watch?v=" + validVideoID,
		"https://youtube.com/watch%2F?v=" + validVideoID,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	sentinels := []error{
		ErrInvalidURL,
		ErrUnsupportedHost,
		ErrMissingVideoID,
		ErrInvalidVideoID,
	}

	f.Fuzz(func(t *testing.T, raw string) {
		id, err := ParseVideoURL(raw)
		if err == nil {
			if !isValidVideoID(string(id)) {
				t.Fatalf("ParseVideoURL(%q) returned invalid ID %q", raw, id)
			}
			return
		}
		if id != "" {
			t.Fatalf("ParseVideoURL(%q) returned ID %q alongside error %v", raw, id, err)
		}

		matches := 0
		for _, sentinel := range sentinels {
			if errors.Is(err, sentinel) {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("ParseVideoURL(%q) error %v matches %d sentinels, want exactly 1", raw, err, matches)
		}
	})
}
