// Package tui implements Lyro's interactive terminal interface.
//
// The package follows Bubble Tea's Elm architecture: Model holds all UI state,
// Update reacts to messages, and View renders the current state. Provider I/O is
// never performed in Update or View; it runs inside a tea.Cmd so the event loop
// stays responsive.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

// Lookup resolves a YouTube URL into a song and its lyrics. It is satisfied by
// *application.LookupService.
type Lookup interface {
	Lookup(ctx context.Context, rawURL string) (application.LookupResult, error)
}

type state uint8

const (
	stateInput state = iota
	stateLoading
	stateReady
	stateError
)

// lookupResultMsg carries the outcome of one asynchronous lookup. requestID
// identifies the request that produced it so stale results can be ignored.
type lookupResultMsg struct {
	requestID int
	result    application.LookupResult
	err       error
}

// Model is the Bubble Tea model for Lyro's interactive interface.
type Model struct {
	lookup Lookup

	baseCtx    context.Context
	requestCtx context.Context
	cancel     context.CancelFunc

	input    textinput.Model
	viewport viewport.Model
	spinner  spinner.Model

	state state

	initialURL      string
	nextRequestID   int
	activeRequestID int

	result application.LookupResult
	errMsg string

	width  int
	height int
	ready  bool

	showHelp bool
}

// NewModel builds the interactive model. initialURL may be empty, in which case
// the model opens on the URL input screen. When it is set, the model starts in
// the loading state and Init performs the lookup.
//
// ctx bounds provider calls and is normally the program context.
func NewModel(ctx context.Context, lookup Lookup, initialURL string) Model {
	if ctx == nil {
		ctx = context.Background()
	}

	input := textinput.New()
	input.Prompt = "› "
	input.Placeholder = "https://music.youtube.com/watch?v=..."
	input.CharLimit = 2048
	input.Width = 48
	input.Focus()

	vp := viewport.New(0, 0)
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	model := Model{
		lookup:     lookup,
		baseCtx:    ctx,
		input:      input,
		viewport:   vp,
		spinner:    sp,
		state:      stateInput,
		width:      80,
		height:     24,
		initialURL: strings.TrimSpace(initialURL),
	}

	if model.initialURL != "" {
		model.startLookup(model.initialURL)
	}

	return model
}

// Init starts the initial asynchronous work. A URL supplied on the command line
// begins loading immediately; otherwise only the input cursor blinks.
func (m Model) Init() tea.Cmd {
	cmds := make([]tea.Cmd, 0, 3)

	switch m.state {
	case stateInput:
		cmds = append(cmds, textinput.Blink)
	case stateLoading:
		cmds = append(cmds, m.spinner.Tick, m.lookupCmd(m.initialURL, m.activeRequestID))
	}

	return tea.Batch(cmds...)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		return m, nil

	case spinner.TickMsg:
		// Ignore ticks that arrive after loading finished so the spinner does
		// not keep scheduling renders on the lyrics or input screens.
		if m.state != stateLoading {
			return m, nil
		}

		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case lookupResultMsg:
		return m.handleLookupResult(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)

	default:
		return m.forward(msg)
	}
}

// View implements tea.Model.
func (m Model) View() string {
	if !m.ready {
		return "Starting Lyro…"
	}

	switch m.state {
	case stateInput:
		return m.inputView()
	case stateLoading:
		return m.loadingView()
	case stateReady:
		return m.lyricsView()
	case stateError:
		return m.errorView()
	default:
		return ""
	}
}

// startLookup cancels any in-flight request, records the new request and
// switches to the loading state. The caller is responsible for returning the
// lookup command.
func (m *Model) startLookup(rawURL string) {
	if m.cancel != nil {
		m.cancel()
	}

	m.nextRequestID++
	m.activeRequestID = m.nextRequestID
	m.requestCtx, m.cancel = context.WithCancel(m.baseCtx)

	m.state = stateLoading
	m.initialURL = rawURL
	m.result = application.LookupResult{}
	m.errMsg = ""
	m.showHelp = false
	m.input.Blur()
}

// lookupCmd runs one lookup outside the event loop.
func (m Model) lookupCmd(rawURL string, requestID int) tea.Cmd {
	lookup := m.lookup
	ctx := m.requestCtx
	if ctx == nil {
		ctx = m.baseCtx
	}

	return func() tea.Msg {
		if lookup == nil {
			return lookupResultMsg{
				requestID: requestID,
				err:       errors.New("lookup service is not configured"),
			}
		}

		result, err := lookup.Lookup(ctx, rawURL)

		return lookupResultMsg{requestID: requestID, result: result, err: err}
	}
}

func (m Model) handleLookupResult(msg lookupResultMsg) (tea.Model, tea.Cmd) {
	// A result from an earlier request must never overwrite newer state.
	if msg.requestID != m.activeRequestID {
		return m, nil
	}

	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}

	if msg.err != nil {
		m.state = stateError
		m.errMsg = friendlyError(msg.err)
		return m, nil
	}

	m.state = stateReady
	m.result = msg.result
	m.errMsg = ""
	m.setLyricsContent()
	m.viewport.GotoTop()

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	}

	switch m.state {
	case stateInput:
		return m.handleInputKey(msg)
	case stateLoading:
		return m.handleLoadingKey(msg)
	case stateReady:
		return m.handleReadyKey(msg)
	case stateError:
		return m.handleErrorKey(msg)
	default:
		return m, nil
	}
}

func (m Model) handleInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		rawURL := strings.TrimSpace(m.input.Value())
		if rawURL == "" {
			m.errMsg = "Enter a YouTube or YouTube Music URL."
			return m, nil
		}
		if _, err := domain.ParseVideoURL(rawURL); err != nil {
			m.errMsg = friendlyError(err)
			return m, nil
		}

		m.startLookup(rawURL)
		return m, tea.Batch(m.spinner.Tick, m.lookupCmd(rawURL, m.activeRequestID))

	case "esc":
		m.input.Reset()
		m.errMsg = ""
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)

	return m, cmd
}

func (m Model) handleLoadingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() != "esc" {
		return m, nil
	}

	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}

	// Invalidate the in-flight result even if the provider ignores cancellation.
	m.activeRequestID = 0
	m.state = stateInput
	m.errMsg = ""
	m.input.Focus()

	return m, textinput.Blink
}

func (m Model) handleReadyKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		m.state = stateInput
		m.result = application.LookupResult{}
		m.errMsg = ""
		m.input.Reset()
		m.input.Focus()
		return m, textinput.Blink
	case "?":
		m.showHelp = !m.showHelp
		m.setLyricsContent()
		return m, nil
	case "home", "g":
		m.viewport.GotoTop()
		return m, nil
	case "end", "G":
		m.viewport.GotoBottom()
		return m, nil
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)

	return m, cmd
}

func (m Model) handleErrorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc", "enter":
		m.state = stateInput
		m.errMsg = ""
		m.input.Focus()
		return m, textinput.Blink
	default:
		return m, nil
	}
}

// forward sends non-key messages to the active component. Key messages are
// handled explicitly so global bindings cannot be swallowed by a widget.
func (m Model) forward(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.state {
	case stateInput:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	case stateReady:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
}

// resize recomputes component dimensions after a terminal resize. Terminals
// that report a zero size (or a platform that cannot answer the ioctl) fall
// back to a conventional 80x24 layout instead of rendering nothing.
func (m *Model) resize() {
	if m.width <= 0 {
		m.width = 80
	}
	if m.height <= 0 {
		m.height = 24
	}

	m.ready = true
	m.input.Width = max(10, m.width-6)
	// The viewport pads every line to its width. Leave room for the gutter so
	// the rendered line never exceeds the terminal width and wraps.
	m.viewport.Width = m.contentWidth()

	if m.state == stateReady {
		m.setLyricsContent()
	}
}

// contentWidth is the usable lyrics width after the two-space gutter.
func (m Model) contentWidth() int {
	return max(10, m.width-4)
}

// viewportHeight reserves space for the song header, the footer and the blank
// lines that separate them from the lyrics. It never returns less than three
// rows.
func (m Model) viewportHeight() int {
	chrome := lipgloss.Height(m.songHeaderView()) + lipgloss.Height(m.readyFooterView()) + 2

	return max(3, m.height-chrome)
}

// setLyricsContent wraps the lyrics for the current terminal width. It keeps
// the existing scroll position so resizing does not jump the reader back to the
// top; new results call GotoTop explicitly.
func (m *Model) setLyricsContent() {
	m.viewport.Height = m.viewportHeight()
	m.viewport.SetContent(wrapText(sanitizeLyrics(m.result.Lyrics.Text), m.contentWidth()))
}

// friendlyError converts provider failures into short, safe messages. Unknown
// failures are shown with their provider context, which adapters guarantee does
// not include URLs, tokens or response bodies.
func friendlyError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, domain.ErrAmbiguousSongMatch):
		return "Multiple songs matched, so Lyro won't guess."
	case errors.Is(err, domain.ErrLyricsNotFound):
		return "No lyrics were found for this song."
	case errors.Is(err, domain.ErrSongNotFound):
		return "No song was found for that video."
	case errors.Is(err, domain.ErrVideoUnavailable):
		return "This video is unavailable. It may be private, age-restricted, or region-locked."
	case errors.Is(err, context.Canceled):
		return "Lookup canceled."
	case errors.Is(err, context.DeadlineExceeded):
		return "The lookup timed out. Try again."
	case errors.Is(err, domain.ErrInvalidURL),
		errors.Is(err, domain.ErrUnsupportedHost),
		errors.Is(err, domain.ErrMissingVideoID),
		errors.Is(err, domain.ErrInvalidVideoID):
		return "Enter a valid YouTube or YouTube Music URL."
	default:
		return fmt.Sprintf("Lookup failed: %v", err)
	}
}
