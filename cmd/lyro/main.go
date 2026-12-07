package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/cli"
	"github.com/0x404Arch/lyro/internal/infrastructure/youtube"
)

// Command lyro resolves a YouTube Music URL and prints available song metadata.
func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, os.Args[1:], newResolver, os.Stdout, os.Stderr)
}

// newResolver builds the metadata-backed resolver. It is passed to the CLI as
// a factory so that no provider process is started until the arguments and URL
// have been validated.
func newResolver() (cli.SongResolver, error) {
	service, err := application.NewResolveService(youtube.NewMetadataProvider())
	if err != nil {
		return nil, fmt.Errorf("create resolve service: %w", err)
	}

	return service, nil
}
