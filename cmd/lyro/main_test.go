package main

import (
	"strings"
	"testing"
)

func TestNewResolver(t *testing.T) {
	t.Run("missing key", func(t *testing.T) {
		t.Setenv(envYouTubeAPIKey, "")

		resolver, err := newResolver()
		if err == nil {
			t.Fatalf("newResolver() error = nil, want error")
		}
		if resolver != nil {
			t.Fatalf("newResolver() resolver = %+v, want nil", resolver)
		}
		if !strings.Contains(err.Error(), envYouTubeAPIKey) {
			t.Fatalf("newResolver() error = %q, want it to mention %s", err, envYouTubeAPIKey)
		}
	})

	t.Run("blank key", func(t *testing.T) {
		t.Setenv(envYouTubeAPIKey, "   ")

		resolver, err := newResolver()
		if err == nil {
			t.Fatalf("newResolver() error = nil, want error")
		}
		if resolver != nil {
			t.Fatalf("newResolver() resolver = %+v, want nil", resolver)
		}
		if !strings.Contains(err.Error(), envYouTubeAPIKey) {
			t.Fatalf("newResolver() error = %q, want it to mention %s", err, envYouTubeAPIKey)
		}
	})

	t.Run("configured key", func(t *testing.T) {
		t.Setenv(envYouTubeAPIKey, "test-api-key")

		resolver, err := newResolver()
		if err != nil {
			t.Fatalf("newResolver() unexpected error: %v", err)
		}
		if resolver == nil {
			t.Fatalf("newResolver() resolver = nil, want a usable resolver")
		}
	})
}
