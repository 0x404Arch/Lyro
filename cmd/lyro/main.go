package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/cli"
	"github.com/0x404Arch/lyro/internal/infrastructure/youtube"
)

// envYouTubeAPIKey names the environment variable that supplies the YouTube
// Data API v3 key.
const envYouTubeAPIKey = "YOUTUBE_API_KEY"

// Command lyro resolves a YouTube Music URL and prints available song metadata.
func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, os.Args[1:], newResolver, os.Stdout, os.Stderr)
}

// newResolver builds the metadata-backed resolver from environment
// configuration. It is passed to the CLI as a factory so that no provider is
// constructed until the arguments and URL have been validated.
func newResolver() (cli.SongResolver, error) {
	provider, err := youtube.NewMetadataProvider(os.Getenv(envYouTubeAPIKey), nil)
	if err != nil {
		if errors.Is(err, youtube.ErrMissingAPIKey) {
			return nil, fmt.Errorf("%s is required to resolve song metadata", envYouTubeAPIKey)
		}
		return nil, fmt.Errorf("create youtube metadata provider: %w", err)
	}

	service, err := application.NewResolveService(provider)
	if err != nil {
		return nil, fmt.Errorf("create resolve service: %w", err)
	}

	return service, nil
}
