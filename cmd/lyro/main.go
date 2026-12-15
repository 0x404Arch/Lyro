package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/mattn/go-isatty"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/cli"
	"github.com/0x404Arch/lyro/internal/infrastructure/config"
	"github.com/0x404Arch/lyro/internal/infrastructure/genius"
	"github.com/0x404Arch/lyro/internal/infrastructure/youtube"
	"github.com/0x404Arch/lyro/internal/tui"
)

// Command lyro resolves a YouTube Music URL and shows the song's lyrics.
func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.RunWithOptions(ctx, os.Args[1:], cli.Options{
		Lookup:      newLookup,
		NewTUI:      newTUI,
		Interactive: interactiveTerminal(),
	}, os.Stdout, os.Stderr)
}

// interactiveTerminal reports whether both ends of the process are terminals.
// Pipes, redirects and CI runs fall back to plain-text output.
func interactiveTerminal() bool {
	return isTerminal(os.Stdin) && isTerminal(os.Stdout)
}

func isTerminal(file *os.File) bool {
	fd := file.Fd()

	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// newTUI builds the interactive interface around the same lookup service used
// by the plain-text command. The service is constructed on the first lookup so
// `lyro` can open its URL prompt before credentials are needed.
func newTUI() (cli.TUI, error) {
	runner, err := tui.NewRunner(&lazyLookup{build: newLookup})
	if err != nil {
		return nil, fmt.Errorf("create tui runner: %w", err)
	}

	return runner, nil
}

// lazyLookup defers configuration and provider construction until the first
// interactive lookup.
type lazyLookup struct {
	build func() (cli.SongLookup, error)

	once   sync.Once
	lookup cli.SongLookup
	err    error
}

func (l *lazyLookup) Lookup(ctx context.Context, rawURL string) (application.LookupResult, error) {
	l.once.Do(func() {
		l.lookup, l.err = l.build()
	})
	if l.err != nil {
		return application.LookupResult{}, fmt.Errorf("build lookup service: %w", l.err)
	}
	if l.lookup == nil {
		return application.LookupResult{}, fmt.Errorf("build lookup service: no lookup configured")
	}

	return l.lookup.Lookup(ctx, rawURL)
}

// newLookup builds the end-to-end lookup service. It is passed to the CLI as a
// factory so configuration is only read after the arguments and URL have been
// validated, and no provider is contacted until then.
func newLookup() (cli.SongLookup, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load configuration: %w", err)
	}

	search, err := genius.NewClient(cfg.GeniusToken, &http.Client{Timeout: cfg.HTTPTimeout})
	if err != nil {
		return nil, fmt.Errorf("create genius client: %w", err)
	}

	lyrics, err := genius.NewLyricsProvider(search, nil)
	if err != nil {
		return nil, fmt.Errorf("create genius lyrics provider: %w", err)
	}

	service, err := application.NewLookupService(youtube.NewMetadataProvider(), lyrics)
	if err != nil {
		return nil, fmt.Errorf("create lookup service: %w", err)
	}

	return service, nil
}
