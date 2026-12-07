package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    slog.Level
		wantErr bool
	}{
		{name: "empty uses default", input: "", want: DefaultLevel},
		{name: "whitespace uses default", input: "  ", want: DefaultLevel},
		{name: "debug", input: "debug", want: slog.LevelDebug},
		{name: "info uppercase", input: "INFO", want: slog.LevelInfo},
		{name: "warn with padding", input: " warn ", want: slog.LevelWarn},
		{name: "error", input: "error", want: slog.LevelError},
		{name: "unknown level", input: "verbose", want: DefaultLevel, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseLevel(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseLevel(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseLevel(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseLevelErrorIsActionable(t *testing.T) {
	t.Parallel()

	_, err := ParseLevel("loud")
	if err == nil {
		t.Fatal("ParseLevel(\"loud\") error = nil, want error")
	}

	for _, want := range []string{"loud", "debug", "info", "warn", "error"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ParseLevel error %q does not mention %q", err, want)
		}
	}
}

func TestNewHonoursLevel(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := New(&buf, slog.LevelWarn)

	logger.Info("hidden")
	if buf.Len() != 0 {
		t.Fatalf("logger at warn level wrote info record: %q", buf.String())
	}

	logger.Warn("visible")
	out := buf.String()
	for _, want := range []string{"level=WARN", "msg=visible"} {
		if !strings.Contains(out, want) {
			t.Errorf("warn output %q does not contain %q", out, want)
		}
	}
}

func TestFromEnv(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		wantInfo bool
		wantErr  bool
	}{
		{name: "empty uses quiet default", value: "", wantInfo: false},
		{name: "debug enables info", value: "debug", wantInfo: true},
		{name: "invalid value", value: "verbose", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EnvLogLevel, tt.value)

			var buf bytes.Buffer
			logger, err := FromEnv(&buf)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromEnv() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}

			logger.Info("hello")
			if got := buf.Len() > 0; got != tt.wantInfo {
				t.Errorf("FromEnv() info record present = %v, want %v (output %q)", got, tt.wantInfo, buf.String())
			}
		})
	}
}
