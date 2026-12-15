package main

import (
	"strings"
	"testing"

	"github.com/0x404Arch/lyro/internal/infrastructure/config"
)

func TestNewTUIDoesNotRequireTokenUntilLookup(t *testing.T) {
	t.Setenv("GENIUS_TOKEN", "")

	ui, err := newTUI()
	if err != nil {
		t.Fatalf("newTUI() unexpected error: %v", err)
	}
	if ui == nil {
		t.Fatal("newTUI() = nil, want an interactive interface")
	}
}

func TestNewLookupRequiresGeniusToken(t *testing.T) {
	t.Setenv("GENIUS_TOKEN", "")

	lookup, err := newLookup()
	if err == nil {
		t.Fatal("newLookup() error = nil, want a missing-token error")
	}
	if lookup != nil {
		t.Fatalf("newLookup() lookup = %+v, want nil", lookup)
	}
	if !strings.Contains(err.Error(), config.ErrMissingGeniusToken.Error()) {
		t.Fatalf("newLookup() error = %q, want it to mention %q", err, config.ErrMissingGeniusToken)
	}
}

func TestNewLookupDoesNotRequireYouTubeAPIKey(t *testing.T) {
	t.Setenv("GENIUS_TOKEN", "test-token")
	t.Setenv("YOUTUBE_API_KEY", "")

	lookup, err := newLookup()
	if err != nil {
		t.Fatalf("newLookup() unexpected error: %v", err)
	}
	if lookup == nil {
		t.Fatal("newLookup() lookup = nil, want a usable lookup")
	}
}

func TestNewLookupIgnoresLegacyYouTubeAPIKey(t *testing.T) {
	t.Setenv("GENIUS_TOKEN", "test-token")
	t.Setenv("YOUTUBE_API_KEY", "legacy-api-key")

	lookup, err := newLookup()
	if err != nil {
		t.Fatalf("newLookup() unexpected error: %v", err)
	}
	if lookup == nil {
		t.Fatal("newLookup() lookup = nil, want a usable lookup")
	}
}
