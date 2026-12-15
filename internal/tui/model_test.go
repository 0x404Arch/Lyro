package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/0x404Arch/lyro/internal/application"
	"github.com/0x404Arch/lyro/internal/domain"
)

const testURL = "https://music.youtube.com/watch?v=dQw4w9WgXcQ"

type fakeLookup struct {
	result   application.LookupResult
	err      error
	byURL    map[string]application.LookupResult
	errByURL map[string]error
	calls    int
	lastURL  string
	ctx      context.Context
}

func (f *fakeLookup) Lookup(ctx context.Context, rawURL string) (application.LookupResult, error) {
	f.calls++
	f.lastURL = rawURL
	f.ctx = ctx

	if err, ok := f.errByURL[rawURL]; ok {
		return application.LookupResult{}, err
	}
	if result, ok := f.byURL[rawURL]; ok {
		return result, nil
	}

	return f.result, f.err
}

type blockingLookup struct {
	started chan struct{}
	done    chan struct{}
	ctx     context.Context
}

func (f *blockingLookup) Lookup(ctx context.Context, _ string) (application.LookupResult, error) {
	f.ctx = ctx
	close(f.started)
	<-ctx.Done()
	close(f.done)

	return application.LookupResult{}, ctx.Err()
}

func testResult() application.LookupResult {
	return application.LookupResult{
		Song: domain.Song{
			VideoID:  domain.VideoID("dQw4w9WgXcQ"),
			Title:    "Never Gonna Give You Up",
			Channel:  "Rick Astley",
			Duration: 3*time.Minute + 33*time.Second,
		},
		Lyrics: domain.Lyrics{
			Text:   "We're no strangers to love\nYou know the rules and so do I",
			Source: "genius",
		},
	}
}

func updateModel(t *testing.T, model Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()

	next, cmd := model.Update(msg)
	updated, ok := next.(Model)
	if !ok {
		t.Fatalf("Update() returned %T, want Model", next)
	}

	return updated, cmd
}

func resize(t *testing.T, model Model) Model {
	t.Helper()

	model, _ = updateModel(t, model, tea.WindowSizeMsg{Width: 80, Height: 24})

	return model
}

func collectMessages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var messages []tea.Msg
		for _, batchCmd := range batch {
			messages = append(messages, collectMessages(batchCmd)...)
		}
		return messages
	}

	return []tea.Msg{msg}
}

func lookupResult(t *testing.T, messages []tea.Msg) lookupResultMsg {
	t.Helper()

	for _, msg := range messages {
		if result, ok := msg.(lookupResultMsg); ok {
			return result
		}
	}
	t.Fatalf("no lookupResultMsg in %v", messages)

	return lookupResultMsg{}
}

func key(runes string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(runes)}
}

func TestNewModelStartsOnInput(t *testing.T) {
	t.Parallel()

	model := resize(t, NewModel(context.Background(), &fakeLookup{result: testResult()}, ""))

	if model.state != stateInput {
		t.Fatalf("state = %v, want stateInput", model.state)
	}
	if !model.input.Focused() {
		t.Fatal("input is not focused")
	}

	view := model.View()
	for _, want := range []string{"Lyro", "YouTube Music URL", "enter lookup", "ctrl+c quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() does not contain %q:\n%s", want, view)
		}
	}
}

func TestInitStartsInitialLookup(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := NewModel(context.Background(), lookup, testURL)

	if model.state != stateLoading {
		t.Fatalf("state = %v, want stateLoading", model.state)
	}
	if model.activeRequestID == 0 {
		t.Fatal("activeRequestID = 0, want a request ID")
	}

	messages := collectMessages(model.Init())
	result := lookupResult(t, messages)
	if result.requestID != model.activeRequestID {
		t.Fatalf("result requestID = %d, want %d", result.requestID, model.activeRequestID)
	}
	if lookup.calls != 1 {
		t.Fatalf("lookup calls = %d, want 1", lookup.calls)
	}
	if lookup.lastURL != testURL {
		t.Fatalf("lookup URL = %q, want %q", lookup.lastURL, testURL)
	}

	model = resize(t, model)
	model, _ = updateModel(t, model, result)

	if model.state != stateReady {
		t.Fatalf("state = %v, want stateReady (err %q)", model.state, model.errMsg)
	}

	view := model.View()
	for _, want := range []string{
		"Never Gonna Give You Up",
		"Rick Astley",
		"3:33",
		"Source: genius",
		"We're no strangers to love",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("View() does not contain %q:\n%s", want, view)
		}
	}
}

func TestEnterStartsLookup(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := resize(t, NewModel(context.Background(), lookup, ""))
	model.input.SetValue(testURL)

	model, cmd := updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})
	if model.state != stateLoading {
		t.Fatalf("state = %v, want stateLoading", model.state)
	}

	result := lookupResult(t, collectMessages(cmd))
	if result.err != nil {
		t.Fatalf("lookup error = %v", result.err)
	}

	model, _ = updateModel(t, model, result)
	if model.state != stateReady {
		t.Fatalf("state = %v, want stateReady", model.state)
	}
	if model.result.Song.Title != "Never Gonna Give You Up" {
		t.Errorf("title = %q, want the resolved title", model.result.Song.Title)
	}
}

func TestInvalidURLDoesNotCallLookup(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := resize(t, NewModel(context.Background(), lookup, ""))
	model.input.SetValue("not-a-url")

	model, cmd := updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})

	if cmd != nil {
		t.Errorf("Update() command = %v, want nil for invalid input", cmd)
	}
	if model.state != stateInput {
		t.Errorf("state = %v, want stateInput", model.state)
	}
	if lookup.calls != 0 {
		t.Errorf("lookup calls = %d, want 0", lookup.calls)
	}
	if !strings.Contains(model.errMsg, "Enter a valid YouTube or YouTube Music URL") {
		t.Errorf("errMsg = %q, want a URL hint", model.errMsg)
	}
}

func TestLookupErrorShowsFriendlyMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "lyrics not found", err: domain.ErrLyricsNotFound, want: "No lyrics were found for this song."},
		{name: "song not found", err: domain.ErrSongNotFound, want: "No song was found for that video."},
		{name: "ambiguous", err: domain.ErrAmbiguousSongMatch, want: "Multiple songs matched"},
		{name: "video unavailable", err: domain.ErrVideoUnavailable, want: "This video is unavailable"},
		{name: "deadline", err: context.DeadlineExceeded, want: "timed out"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lookup := &fakeLookup{err: tt.err}
			model := resize(t, NewModel(context.Background(), lookup, ""))
			model.input.SetValue(testURL)

			model, cmd := updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})
			model, _ = updateModel(t, model, lookupResult(t, collectMessages(cmd)))

			if model.state != stateError {
				t.Fatalf("state = %v, want stateError", model.state)
			}
			if !strings.Contains(model.errMsg, tt.want) {
				t.Errorf("errMsg = %q, want it to contain %q", model.errMsg, tt.want)
			}
			if view := model.View(); !strings.Contains(view, tt.want) {
				t.Errorf("View() does not contain %q:\n%s", tt.want, view)
			}
		})
	}
}

func TestStaleLookupResultIsIgnored(t *testing.T) {
	t.Parallel()

	first := testResult()
	first.Song.Title = "First Song"
	second := testResult()
	second.Song.Title = "Second Song"

	lookup := &fakeLookup{byURL: map[string]application.LookupResult{
		"https://youtu.be/aaaaaaaaaaa": first,
		"https://youtu.be/bbbbbbbbbbb": second,
	}}

	model := resize(t, NewModel(context.Background(), lookup, ""))
	model.input.SetValue("https://youtu.be/aaaaaaaaaaa")
	model, firstCmd := updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEsc})
	model.input.SetValue("https://youtu.be/bbbbbbbbbbb")
	model, secondCmd := updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnter})

	model, _ = updateModel(t, model, lookupResult(t, collectMessages(firstCmd)))
	if model.state != stateLoading {
		t.Fatalf("state = %v, want stateLoading after a stale result", model.state)
	}
	if model.result.Song.Title != "" {
		t.Errorf("stale result overwrote the model: %q", model.result.Song.Title)
	}

	model, _ = updateModel(t, model, lookupResult(t, collectMessages(secondCmd)))
	if model.state != stateReady {
		t.Fatalf("state = %v, want stateReady", model.state)
	}
	if model.result.Song.Title != "Second Song" {
		t.Errorf("title = %q, want Second Song", model.result.Song.Title)
	}
}

func TestEscapeCancelsLoading(t *testing.T) {
	t.Parallel()

	lookup := &blockingLookup{started: make(chan struct{}), done: make(chan struct{})}
	model := NewModel(context.Background(), lookup, testURL)

	msgCh := make(chan tea.Msg, 1)
	go func() {
		msgCh <- model.lookupCmd(model.initialURL, model.activeRequestID)()
	}()

	<-lookup.started

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEsc})

	if model.state != stateInput {
		t.Fatalf("state = %v, want stateInput", model.state)
	}
	if model.activeRequestID != 0 {
		t.Errorf("activeRequestID = %d, want 0", model.activeRequestID)
	}

	select {
	case <-lookup.done:
	case <-time.After(time.Second):
		t.Fatal("lookup was not canceled")
	}

	model, _ = updateModel(t, model, <-msgCh)
	if model.state != stateInput {
		t.Errorf("state = %v, want the canceled result to be ignored", model.state)
	}
}

func TestScrollKeys(t *testing.T) {
	t.Parallel()

	result := testResult()
	result.Lyrics.Text = strings.Repeat("A lyric line\n", 100)

	lookup := &fakeLookup{result: result}
	model := resize(t, NewModel(context.Background(), lookup, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	if model.viewport.Height == 0 {
		t.Fatal("viewport height = 0, want a scrollable area")
	}

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyPgDown})
	if model.viewport.YOffset == 0 {
		t.Fatal("page down did not scroll the viewport")
	}

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyHome})
	if model.viewport.YOffset != 0 {
		t.Errorf("home left YOffset = %d, want 0", model.viewport.YOffset)
	}

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEnd})
	if model.viewport.YOffset == 0 {
		t.Error("end did not scroll to the bottom")
	}

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyPgUp})
	if model.viewport.YOffset == 0 {
		t.Error("page up did not scroll the viewport")
	}
}

func TestHelpToggle(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := resize(t, NewModel(context.Background(), lookup, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	model, _ = updateModel(t, model, key("?"))
	if !model.showHelp {
		t.Fatal("showHelp = false, want true")
	}
	if view := model.View(); !strings.Contains(view, "close help") {
		t.Errorf("View() does not show the help panel:\n%s", view)
	}

	model, _ = updateModel(t, model, key("?"))
	if model.showHelp {
		t.Fatal("showHelp = true, want false")
	}
}

func TestQuitKeys(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		msg  tea.KeyMsg
	}{
		{name: "ctrl+c", msg: tea.KeyMsg{Type: tea.KeyCtrlC}},
		{name: "q", msg: key("q")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lookup := &fakeLookup{result: testResult()}
			model := resize(t, NewModel(context.Background(), lookup, testURL))
			model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

			_, cmd := updateModel(t, model, tt.msg)
			if cmd == nil {
				t.Fatal("Update() command = nil, want tea.Quit")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatalf("Update() command returned %T, want tea.QuitMsg", cmd())
			}
		})
	}
}

func TestEscapeReturnsToInput(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := resize(t, NewModel(context.Background(), lookup, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyEsc})
	if model.state != stateInput {
		t.Fatalf("state = %v, want stateInput", model.state)
	}
	if model.input.Value() != "" {
		t.Errorf("input value = %q, want empty after returning", model.input.Value())
	}
}

func TestWindowResizePreservesScroll(t *testing.T) {
	t.Parallel()

	result := testResult()
	result.Lyrics.Text = strings.Repeat("A lyric line\n", 100)

	lookup := &fakeLookup{result: result}
	model := resize(t, NewModel(context.Background(), lookup, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	model, _ = updateModel(t, model, tea.KeyMsg{Type: tea.KeyPgDown})
	before := model.viewport.YOffset
	if before == 0 {
		t.Fatal("page down did not scroll")
	}

	model, _ = updateModel(t, model, tea.WindowSizeMsg{Width: 100, Height: 30})
	if model.viewport.YOffset != before {
		t.Errorf("YOffset after resize = %d, want %d", model.viewport.YOffset, before)
	}
}

func TestLyricsViewFitsTerminalWidth(t *testing.T) {
	t.Parallel()

	result := testResult()
	result.Lyrics.Text = strings.Repeat("A fairly long lyric line that should wrap cleanly inside the viewport. ", 20)

	for _, width := range []int{40, 60, 80, 120} {
		width := width
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			t.Parallel()

			lookup := &fakeLookup{result: result}
			model := NewModel(context.Background(), lookup, testURL)
			model, _ = updateModel(t, model, tea.WindowSizeMsg{Width: width, Height: 24})
			model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

			for _, help := range []bool{false, true} {
				if help {
					model, _ = updateModel(t, model, key("?"))
				}

				view := model.View()
				for _, line := range strings.Split(view, "\n") {
					if got := lipgloss.Width(line); got > width {
						t.Errorf("help=%t line width = %d, want <= %d: %q", help, got, width, line)
					}
				}
				if got := lipgloss.Height(view); got > 24 {
					t.Errorf("help=%t view height = %d, want <= 24", help, got)
				}
			}
		})
	}
}

func TestZeroWindowSizeFallsBackToDefault(t *testing.T) {
	t.Parallel()

	model := NewModel(context.Background(), &fakeLookup{result: testResult()}, "")
	model, _ = updateModel(t, model, tea.WindowSizeMsg{Width: 0, Height: 0})

	if !model.ready {
		t.Fatal("ready = false after a zero-size window message")
	}
	if model.width != 80 || model.height != 24 {
		t.Errorf("size = %dx%d, want 80x24", model.width, model.height)
	}
	if view := model.View(); strings.Contains(view, "Starting Lyro") {
		t.Errorf("View() still shows the startup placeholder:\n%s", view)
	}
}

func TestSpinnerStopsWhenNotLoading(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{result: testResult()}
	model := resize(t, NewModel(context.Background(), lookup, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	if model.state != stateReady {
		t.Fatalf("state = %v, want stateReady", model.state)
	}

	if _, cmd := updateModel(t, model, spinner.TickMsg{}); cmd != nil {
		t.Error("Update() scheduled another spinner tick outside the loading state")
	}
}

func TestModelWithoutLookupShowsError(t *testing.T) {
	t.Parallel()

	model := resize(t, NewModel(context.Background(), nil, testURL))
	model, _ = updateModel(t, model, lookupResult(t, collectMessages(model.Init())))

	if model.state != stateError {
		t.Fatalf("state = %v, want stateError", model.state)
	}
	if !strings.Contains(model.errMsg, "not configured") {
		t.Errorf("errMsg = %q, want a configuration error", model.errMsg)
	}
}

func TestNewRunnerRejectsNilLookup(t *testing.T) {
	t.Parallel()

	runner, err := NewRunner(nil)
	if err == nil {
		t.Fatal("NewRunner(nil) error = nil, want error")
	}
	if runner != nil {
		t.Fatalf("NewRunner(nil) = %+v, want nil", runner)
	}
}

func TestFriendlyError(t *testing.T) {
	t.Parallel()

	if got := friendlyError(errors.New("provider exploded")); !strings.Contains(got, "provider exploded") {
		t.Errorf("friendlyError() = %q, want the provider context", got)
	}
}
