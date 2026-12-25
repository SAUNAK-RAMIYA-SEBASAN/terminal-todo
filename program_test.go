package main

import (
	"io"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestRealProgram runs the actual app without a screen, so saves really
// happen in parallel with key presses. Run it with -race to find data races.
func TestRealProgram(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tasks.json")
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()

	p := tea.NewProgram(newModel(st, &fakeClipboard{}, nil), tea.WithInput(nil), tea.WithOutput(io.Discard))
	typ := func(s string) {
		for _, r := range s {
			p.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	go func() {
		for _, title := range []string{"one", "two", "three"} {
			typ("a" + title)
			p.Send(enter)
		}
		for range 100 { // each round trip leaves the list as it was
			p.Send(shiftUp)
			typ(" ")
			p.Send(shiftDown)
			typ(" ")
			typ("u") // and undoing and redoing the last step does too
			p.Send(ctrlR)
		}
		typ("e!")
		p.Send(enter)
		p.Send(shiftUp)
		typ("q")
	}()

	final, err := p.Run()
	if err != nil {
		t.Fatal(err)
	}
	if m := final.(model); m.saved != m.version {
		t.Fatalf("quit with version %d saved, want %d", m.saved, m.version)
	}
	wantFile(t, path, todo("one"), todo("three!"), todo("two"))
}

// TestRealProgramClipboard adds clipboard work in parallel. Its timing is
// random, so it checks that the file matches the final screen.
func TestRealProgramClipboard(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tasks.json")
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()

	m := newModel(st, &fakeClipboard{}, manyTasks(20))
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(io.Discard))
	go func() {
		for range 100 {
			for _, r := range "xpjyYu puK" {
				p.Send(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			p.Send(ctrlR)
		}
		p.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
	}()

	final, err := p.Run()
	if err != nil {
		t.Fatal(err)
	}
	if err := final.(model).saveRemaining(); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, final.(model).tasks...)
}
