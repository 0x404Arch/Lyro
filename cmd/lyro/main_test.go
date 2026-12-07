package main

import "testing"

func TestNewResolverDoesNotRequireYouTubeAPIKey(t *testing.T) {
	t.Setenv("YOUTUBE_API_KEY", "")

	resolver, err := newResolver()
	if err != nil {
		t.Fatalf("newResolver() unexpected error: %v", err)
	}
	if resolver == nil {
		t.Fatal("newResolver() resolver = nil, want a usable resolver")
	}
}

func TestNewResolverIgnoresLegacyYouTubeAPIKey(t *testing.T) {
	t.Setenv("YOUTUBE_API_KEY", "legacy-api-key")

	resolver, err := newResolver()
	if err != nil {
		t.Fatalf("newResolver() unexpected error: %v", err)
	}
	if resolver == nil {
		t.Fatal("newResolver() resolver = nil, want a usable resolver")
	}
}
