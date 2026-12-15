package tui

import (
	"context"
	"errors"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// Runner starts the interactive interface with a lookup service.
type Runner struct {
	lookup Lookup
}

// NewRunner constructs a Runner. It returns an error when lookup is nil.
func NewRunner(lookup Lookup) (*Runner, error) {
	if lookup == nil {
		return nil, errors.New("new tui runner: lookup is required")
	}

	return &Runner{lookup: lookup}, nil
}

// Run starts the Bubble Tea program and blocks until the user quits. A URL may
// be supplied to begin loading immediately; an empty URL opens the input
// screen. The program uses the alternate screen and restores the terminal on
// exit.
func (r *Runner) Run(ctx context.Context, initialURL string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	model := NewModel(ctx, r.lookup, initialURL)
	program := tea.NewProgram(model, tea.WithContext(ctx), tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return fmt.Errorf("run tui: %w", err)
	}

	return nil
}
