package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/0x404Arch/lyro/internal/cli"
)

// Command lyro validates a YouTube Music URL and resolves its video ID.
func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}
