package main

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var (
	enter     = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	shiftUp   = tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}
	shiftDown = tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift}
	ctrlC     = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	ctrlR     = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
)

// app drives the model by hand, so tests decide when each save finishes.
type app struct {
	t       *testing.T
	m       model
	path    string
	clip    *fakeClipboard
	pending tea.Cmd // the save that is running, if any
	copying tea.Cmd // the clipboard write that is running, if any
	quit    bool
}

func newApp(t *testing.T, tasks ...task) *app {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tasks.json")
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.close() })
	clip := &fakeClipboard{}
	a := &app{t: t, path: path, clip: clip, m: newModel(st, clip, tasks)}
	a.resize(80, 24)
	return a
}

func (a *app) send(msg tea.Msg) {
	a.t.Helper()
	wasSaving, wasCopying := a.m.saving, a.m.copying
	switch msg.(type) {
	case savedMsg:
		wasSaving = false
	case copiedMsg:
		wasCopying = false
	}
	next, cmd := a.m.Update(msg)
	a.m = next.(model)
	if cmd == nil {
		return
	}

	saveStarted, copyStarted := a.m.saving && !wasSaving, a.m.copying && !wasCopying
	if saveStarted && a.pending != nil || copyStarted && a.copying != nil {
		a.t.Fatal("two saves or two copies are running at once")
	}
	switch {
	case saveStarted && copyStarted:
		batch := cmd().(tea.BatchMsg)
		a.pending, a.copying = batch[0], batch[1]
	case saveStarted:
		a.pending = cmd
	case copyStarted:
		a.copying = cmd
	default:
		if _, ok := msg.(tea.KeyPressMsg); ok && a.m.mode != modeList {
			return // a cursor blink timer
		}
		switch result := cmd().(type) {
		case tea.QuitMsg:
			a.quit = true
		case clipboardMsg:
			a.send(result)
		}
	}
}

func (a *app) resize(width, height int) {
	a.t.Helper()
	a.send(tea.WindowSizeMsg{Width: width, Height: height})
}

// press sends keys without letting any save finish.
func (a *app) press(keys ...tea.KeyPressMsg) {
	a.t.Helper()
	for _, k := range keys {
		a.send(k)
	}
}

// typ presses one key per character.
func (a *app) typ(s string) {
	a.t.Helper()
	for _, r := range s {
		a.press(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// finishSave completes the running save.
func (a *app) finishSave() {
	a.t.Helper()
	cmd := a.pending
	a.pending = nil
	a.send(cmd())
}

// finishCopy completes the running clipboard write.
func (a *app) finishCopy() {
	a.t.Helper()
	cmd := a.copying
	a.copying = nil
	a.send(cmd())
}

func (a *app) finishAll() {
	a.t.Helper()
	for a.pending != nil || a.copying != nil {
		if a.pending != nil {
			a.finishSave()
		}
		if a.copying != nil {
			a.finishCopy()
		}
	}
}

// want finishes all saves, then checks both the screen state and the file.
func (a *app) want(cursor int, tasks ...task) {
	a.t.Helper()
	a.finishAll()
	if !slices.Equal(a.m.tasks, tasks) || a.m.cursor != cursor {
		a.t.Fatalf("got tasks %v, cursor %d; want %v, cursor %d", a.m.tasks, a.m.cursor, tasks, cursor)
	}
	if a.m.version > 0 {
		wantFile(a.t, a.path, tasks...)
	}
}

func wantFile(t *testing.T, path string, want ...task) {
	t.Helper()
	got, err := loadTasks(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("file has %v, want %v", got, want)
	}
}

func todo(title string) task { return task{Title: title} }
func done(title string) task { return task{Title: title, Done: true} }

func TestAddToggleDelete(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.typ("aquit job")
	a.press(enter)
	a.typ("abuy milk")
	a.press(enter)
	a.want(1, todo("quit job"), todo("buy milk"))
	a.typ(" ")
	a.want(1, todo("quit job"), done("buy milk"))
	a.typ("d")
	a.want(0, todo("quit job"))
	a.typ("d")
	a.want(0)
}

func TestEdit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		do        func(a *app)
		want      string
		wantSaves int
	}{
		{"adds to the end", func(a *app) { a.typ(" two"); a.press(enter) }, "old two", 1},
		{"shortcut keys are just letters", func(a *app) { a.typ("qdjkaeJK"); a.press(enter) }, "oldqdjkaeJK", 1},
		{"trims spaces", func(a *app) { a.typ("er  "); a.press(enter) }, "older", 1},
		{"other languages", func(a *app) { a.typ(" தமிழ் 🎉"); a.press(enter) }, "old தமிழ் 🎉", 1},
		{"esc cancels", func(a *app) { a.typ("xyz"); a.press(esc) }, "old", 0},
		{"unchanged is not saved", func(a *app) { a.press(enter) }, "old", 0},
		{"empty keeps the old title", func(a *app) { a.press(backspace, backspace, backspace, enter) }, "old", 0},
		{"only spaces keeps the old title", func(a *app) {
			a.press(backspace, backspace, backspace)
			a.typ("   ")
			a.press(enter)
		}, "old", 0},
		{"shift+arrows do not move tasks", func(a *app) { a.press(shiftUp, shiftDown, enter) }, "old", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newApp(t, todo("first"), done("old"), todo("last"))
			a.typ("je")
			tt.do(a)
			if a.m.version != tt.wantSaves {
				t.Fatalf("%d changes, want %d", a.m.version, tt.wantSaves)
			}
			// The other tasks and the done mark must stay the same.
			a.want(1, todo("first"), done(tt.want), todo("last"))
		})
	}
}

func TestInputIsEmptyAfterEdit(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("old"))
	a.typ("e")
	a.press(esc)
	a.typ("anew")
	a.press(enter)
	a.want(1, todo("old"), todo("new"))
}

func TestMove(t *testing.T) {
	t.Parallel()
	keys := map[string]struct{ up, down tea.KeyPressMsg }{
		"arrows":  {shiftUp, shiftDown},
		"letters": {tea.KeyPressMsg{Code: 'k', ShiftedCode: 'K', Mod: tea.ModShift, Text: "K"}, tea.KeyPressMsg{Code: 'j', ShiftedCode: 'J', Mod: tea.ModShift, Text: "J"}},
	}
	for name, k := range keys {
		t.Run(name, func(t *testing.T) {
			a := newApp(t, done("a"), todo("b"), todo("c"))
			a.press(k.up) // already at the top
			if a.m.version != 0 {
				t.Fatal("moving past the top should not save")
			}
			a.press(k.down)
			a.want(1, todo("b"), done("a"), todo("c"))
			a.press(k.down)
			a.want(2, todo("b"), todo("c"), done("a"))
			before := a.m.version
			a.press(k.down) // already at the bottom
			if a.m.version != before {
				t.Fatal("moving past the bottom should not save")
			}
			a.press(k.up, k.up)
			a.want(0, done("a"), todo("b"), todo("c"))
		})
	}
}

func TestEmptyList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.typ("ed jkJK")
	a.press(enter, shiftUp, shiftDown)
	if a.m.version != 0 || a.m.mode != modeList {
		t.Fatal("keys should do nothing on an empty list")
	}
}

func TestChangesDuringSave(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.press(shiftDown) // starts a save, which has not finished
	a.typ("e!")
	a.press(enter)
	a.typ(" ")
	a.finishSave()
	if a.pending == nil {
		t.Fatal("the later changes need a second save")
	}
	a.want(1, todo("b"), done("a!"))
}

func TestQuitWaitsForLatestSave(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.press(shiftDown)
	a.typ("e!")
	a.press(enter)
	a.typ("q")
	if a.quit {
		t.Fatal("quit before the save finished")
	}
	a.want(1, todo("b"), todo("a!"))
	if !a.quit {
		t.Fatal("should quit once saved")
	}
}

func TestCtrlCWhileEditingDropsUnfinishedText(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"))
	a.typ("ehalf typed")
	next, cmd := a.m.Update(ctrlC)
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c should quit")
	}
	if got := next.(model).tasks[0].Title; got != "a" {
		t.Fatalf("title = %q", got)
	}
}

func TestStoppedDuringSave(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.press(shiftDown)
	a.typ(" ")
	if err := a.m.saveRemaining(); err != nil {
		t.Fatal(err)
	}
	a.pending() // the first save finally runs, too late
	wantFile(t, a.path, todo("b"), done("a"))
}

func TestFailedSaveKeepsOldFileAndRecovers(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.typ(" ")
	a.finishAll()

	// A folder with the temp file's name makes saving fail.
	blocker := a.path + ".tmp"
	if err := os.Mkdir(blocker, 0o700); err != nil {
		t.Fatal(err)
	}
	a.press(shiftDown)
	a.typ("q")
	a.finishAll()
	if a.m.saveErr == nil || a.quit {
		t.Fatal("a failed save should show an error and stay open")
	}
	wantFile(t, a.path, done("a"), todo("b"))

	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	a.typ("e!")
	a.press(enter)
	a.want(1, todo("b"), done("a!"))
	if a.m.saveErr != nil {
		t.Fatal("the error should be gone")
	}
}

// TestRandomKeys mashes keys and resizes the window while saves and copies
// finish at random moments.
func TestRandomKeys(t *testing.T) {
	t.Parallel()
	keys := []tea.KeyPressMsg{enter, esc, backspace, shiftUp, shiftDown, ctrlR}
	for _, r := range "aedjkJKgG xuucCyYxpp/nN?" {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	for seed := range uint64(20) {
		rng := rand.New(rand.NewPCG(seed, 0))
		a := newApp(t, todo("a"), done("b"), todo("c"))
		var seen, copies [][]task
		for range 300 {
			a.press(keys[rng.IntN(len(keys))])
			seen, copies = append(seen, a.m.tasks), append(copies, slices.Clone(a.m.tasks))
			if a.pending != nil && rng.IntN(4) == 0 {
				a.finishSave()
			}
			if a.copying != nil && rng.IntN(4) == 0 {
				a.finishCopy()
			}
			if a.m.cursor < 0 || a.m.cursor > max(0, len(a.m.tasks)-1) {
				t.Fatalf("seed %d: cursor %d with %d tasks", seed, a.m.cursor, len(a.m.tasks))
			}
			if rng.IntN(5) == 0 {
				a.resize(rng.IntN(130), rng.IntN(40))
			}
			checkScreen(t, a.m)
		}
		a.want(a.m.cursor, a.m.tasks...)
		for i := range seen {
			if !slices.Equal(seen[i], copies[i]) {
				t.Fatalf("seed %d: old tasks were modified in place", seed)
			}
		}
	}
}
