package main

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fakeClipboard keeps tests away from the real clipboard.
type fakeClipboard struct {
	mu   sync.Mutex
	text string
	err  error
}

func (c *fakeClipboard) read() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, c.err
}

func (c *fakeClipboard) write(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.text = text
	}
	return c.err
}

func (a *app) wantNotice(text string) {
	a.t.Helper()
	if !strings.Contains(a.m.notice, text) {
		a.t.Fatalf("notice = %q, want %q", a.m.notice, text)
	}
}

func TestUndoRedoEveryChange(t *testing.T) {
	t.Parallel()
	start := []task{todo("a"), done("b"), todo("c")}
	changes := map[string]func(a *app){
		"add":             func(a *app) { a.typ("anew"); a.press(enter) },
		"edit":            func(a *app) { a.typ("e!"); a.press(enter) },
		"toggle":          func(a *app) { a.typ(" ") },
		"move":            func(a *app) { a.press(shiftDown) },
		"delete":          func(a *app) { a.typ("d") },
		"cut":             func(a *app) { a.typ("x") },
		"paste":           func(a *app) { a.clip.text = "p1\np2"; a.typ("p") },
		"clear completed": func(a *app) { a.typ("c") },
		"clear all":       func(a *app) { a.typ("Cy") },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			a := newApp(t, start...)
			change(a)
			after, cursor := a.m.tasks, a.m.cursor
			if slices.Equal(after, start) {
				t.Fatal("nothing changed")
			}
			a.want(cursor, after...)
			a.typ("u")
			a.want(0, start...)
			a.press(ctrlR)
			a.want(cursor, after...)
		})
	}
}

func TestUndoLimits(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"))
	a.typ("u")
	a.wantNotice("Nothing to undo")
	a.press(ctrlR)
	a.wantNotice("Nothing to redo")

	// A new change after undo throws away the redo steps.
	a.typ(" ue!")
	a.press(enter, ctrlR)
	a.wantNotice("Nothing to redo")

	for range maxUndoSteps + 50 {
		a.typ(" ")
	}
	if len(a.m.undo) != maxUndoSteps {
		t.Errorf("%d undo steps, want %d", len(a.m.undo), maxUndoSteps)
	}

	big := newApp(t, manyTasks(maxUndoRows/4)...)
	big.typ(strings.Repeat(" ", 10))
	if len(big.m.undo) != 4 {
		t.Errorf("%d undo steps for a long list, want 4", len(big.m.undo))
	}
	huge := newApp(t, manyTasks(maxUndoRows+1)...)
	huge.typ("  ")
	if len(huge.m.undo) != 1 {
		t.Errorf("%d undo steps for a huge list, want 1", len(huge.m.undo))
	}
}

// TestUndoAll makes random changes, undoes all of them and redoes them again.
func TestUndoAll(t *testing.T) {
	t.Parallel()
	for seed := range uint64(30) {
		rng := rand.New(rand.NewPCG(seed, 1))
		start := []task{todo("a"), done("b"), todo("c")}
		a := newApp(t, start...)
		a.clip.text = "x\ny"
		for range 80 {
			a.typ(string(" dcpjkJKx"[rng.IntN(9)]))
			a.finishAll()
		}
		end, steps := a.m.tasks, len(a.m.undo)
		a.typ(strings.Repeat("u", steps))
		a.want(a.m.cursor, start...)
		for range steps {
			a.press(ctrlR)
		}
		a.want(a.m.cursor, end...)
	}
}

func TestClear(t *testing.T) {
	t.Parallel()
	a := newApp(t, done("a"), todo("b"), done("c"), todo("d"))
	a.typ("Gc") // the cursor stays on d
	a.want(1, todo("b"), todo("d"))
	a.typ("c")
	a.wantNotice("No completed tasks")

	for _, cancel := range []tea.KeyPressMsg{esc, enter, {Code: 'n', Text: "n"}, {Code: 'q', Text: "q"}} {
		a.typ("C")
		if !strings.Contains(screen(a.m), "Delete all 2 tasks?") {
			t.Fatalf("no question:\n%s", screen(a.m))
		}
		a.press(cancel)
		a.want(1, todo("b"), todo("d"))
	}
	a.typ("Cy")
	a.want(0)
	a.typ("C")
	if a.m.mode != modeList {
		t.Error("clear all should do nothing on an empty list")
	}

	a = newApp(t, done("a"), done("b"))
	a.typ("jc")
	a.want(0)
}

func TestCopyCutPaste(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), done("b"), todo("c"))
	a.typ("Y")
	a.finishAll()
	if want := "[ ] a\n[x] b\n[ ] c"; a.clip.text != want {
		t.Fatalf("clipboard = %q, want %q", a.clip.text, want)
	}
	a.typ("jy")
	a.finishAll()
	a.typ("Gp")
	a.want(3, todo("a"), done("b"), todo("c"), done("b"))
	a.typ("gx")
	a.finishAll()
	a.typ("Gp")
	a.want(3, done("b"), todo("c"), done("b"), todo("a"))

	// Cutting the only task leaves an empty list to paste into.
	a = newApp(t, done("only"))
	a.typ("x")
	a.want(0)
	a.typ("p")
	a.want(0, done("only"))
}

func TestPasteRightAfterCopying(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.clip.text = "old text"
	a.typ("yjy") // neither write has finished
	a.typ("p")
	a.want(2, todo("a"), todo("b"), todo("b"))
	if a.clip.text != "[ ] b" {
		t.Fatalf("clipboard = %q, want the latest copy", a.clip.text)
	}
}

func TestQuitWaitsForCopy(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"))
	a.typ("xq")
	a.finishSave()
	if a.quit {
		t.Fatal("quit before the copy finished: the cut task would be lost")
	}
	a.finishCopy()
	if !a.quit || a.clip.text != "[ ] a" {
		t.Fatalf("quit = %v, clipboard = %q", a.quit, a.clip.text)
	}
}

func TestBrokenClipboard(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.clip.err = errors.New("no clipboard")
	a.typ("p")
	a.wantNotice("Can't read the clipboard")
	a.typ("x")
	a.finishAll()
	a.wantNotice("inside this app only")
	a.typ("p") // a cut task must never be lost
	a.want(1, todo("b"), todo("a"))
}

// The clipboard can answer late, when the user is already doing something else.
func TestPasteArrivesWhileEditing(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"), todo("b"))
	a.typ("e!")
	a.send(clipboardMsg{text: "pasted"})
	a.press(enter)
	a.want(0, todo("a!"), todo("pasted"), todo("b"))
}

func TestTerminalPaste(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"))
	a.send(tea.PasteMsg{Content: "one\r\ntwo"})
	a.want(1, todo("a"), todo("one"), todo("two"))
	a.typ("a")
	a.send(tea.PasteMsg{Content: "typed\ntext"})
	a.press(enter)
	a.want(3, todo("a"), todo("one"), todo("two"), todo("typed text"))
}

func TestParseTasks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text string
		want []task
	}{
		{"", nil},
		{" \n\t\r\n[ ]\n- [x] \n", nil},
		{"plain\r\n  spaces  ", []task{todo("plain"), todo("spaces")}},
		{"- a\n* b\n- [ ] c\n- [x] d\n[X] e", []task{todo("a"), todo("b"), todo("c"), done("d"), done("e")}},
		{"[ ] [x] tricky\n[x] - tricky", []task{todo("[x] tricky"), done("- tricky")}},
		{"-5 degrees\nஅ\n🎉", []task{todo("-5 degrees"), todo("அ"), todo("🎉")}},
		{"tab\there \xff", []task{todo("tab here �")}},
	}
	for _, tt := range tests {
		got, ok := parseTasks(tt.text)
		if !ok || !slices.Equal(got, tt.want) {
			t.Errorf("%q: got %v, want %v", tt.text, got, tt.want)
		}
		if again, _ := parseTasks(formatTasks(got)); !slices.Equal(again, got) {
			t.Errorf("%q: copy and paste changed %v to %v", tt.text, got, again)
		}
	}
	if got, ok := parseTasks(strings.Repeat("x\n", maxPaste)); !ok || len(got) != maxPaste {
		t.Errorf("%d tasks should be allowed", maxPaste)
	}
	for _, text := range []string{strings.Repeat("x\n", maxPaste+1), strings.Repeat("x", maxPasteBytes+1)} {
		a := newApp(t, todo("a"))
		a.clip.text = text
		a.typ("p")
		a.wantNotice("Too much")
		a.want(0, todo("a"))
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("Buy milk"), todo("call mum"), todo("buy bread"), todo("தமிழ்"))
	at := func(cursor int, status string) {
		t.Helper()
		if a.m.cursor != cursor || a.m.searchStatus() != status {
			t.Fatalf("cursor %d, status %q; want %d, %q", a.m.cursor, a.m.searchStatus(), cursor, status)
		}
	}
	a.typ("j/BUY") // starts at "call mum" and ignores case
	at(2, `"BUY" 2/2`)
	a.press(enter)
	a.typ("n") // wraps around
	at(0, `"BUY" 1/2`)
	a.typ("N")
	at(2, `"BUY" 2/2`)
	a.typ("k")
	at(1, `"BUY" 2 found`)
	a.press(esc)
	at(1, "")
	a.typ("n")
	a.wantNotice("Press / to search first")

	a.typ("/zzz")
	at(1, `"zzz" not found`)
	a.press(enter)
	a.typ("nN")
	at(1, `"zzz" not found`)
	a.typ("/தமிழ்")
	at(3, `"தமிழ்" 1/1`)
	a.press(esc) // goes back to where the search started
	at(1, "")

	a.typ("/qdxu ?")
	if a.quit || a.m.version != 0 || a.m.mode != modeSearch {
		t.Fatal("shortcut keys should be plain text while searching")
	}
	a.press(esc)

	// Deleting the matches must not break n.
	a.typ("/buy")
	a.press(enter)
	a.typ("dndnn")
	a.want(0, todo("call mum"), todo("தமிழ்"))
}

func TestHelp(t *testing.T) {
	t.Parallel()
	a := newApp(t, todo("a"))
	a.resize(50, 16) // too short for all the help lines
	a.typ("?")
	if !strings.Contains(screen(a.m), "first / last") {
		t.Fatalf("no help:\n%s", screen(a.m))
	}
	a.typ("k" + strings.Repeat("j", 100) + "d ") // d and space must do nothing
	if !strings.Contains(screen(a.m), "quit (or ctrl+c)") {
		t.Fatalf("can't scroll to the end:\n%s", screen(a.m))
	}
	a.typ("q") // closes the help, not the app
	if a.quit || a.m.mode != modeList {
		t.Fatal("q should only close the help")
	}
	a.want(0, todo("a"))
}
