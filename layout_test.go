package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func screen(m model) string { return ansi.Strip(m.View().Content) }

// checkScreen checks the rules that every screen must follow.
func checkScreen(t *testing.T, m model) {
	t.Helper()
	s := screen(m)
	size := fmt.Sprintf("%dx%d", m.width, m.height)
	lines := strings.Split(s, "\n")
	if m.width == 0 || m.height == 0 {
		return
	}
	if lipgloss.Width(s) > m.width || len(lines) > m.height {
		t.Fatalf("%s: screen is %dx%d:\n%s", size, lipgloss.Width(s), len(lines), s)
	}
	if m.tooSmall() {
		return
	}

	top, bottom := -1, -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if top < 0 {
			top = i
		}
		bottom = i
		left := len(line) - len(strings.TrimLeft(line, " "))
		right := m.width - lipgloss.Width(strings.TrimRight(line, " "))
		if right-left < 0 || right-left > 1 {
			t.Fatalf("%s: line %d is not centered (%d left, %d right):\n%s", size, i, left, right, s)
		}
	}
	above, below := top, m.height-1-bottom
	if below-above < -1 || below-above > 1 {
		t.Fatalf("%s: box is not centered (%d above, %d below):\n%s", size, above, below, s)
	}
	if !strings.Contains(lines[top], "╭") || !strings.Contains(lines[bottom], "╰") {
		t.Fatalf("%s: box is cut off:\n%s", size, s)
	}
	if len(m.tasks) > 0 && m.mode != modeHelp && !strings.Contains(s, "> [") {
		t.Fatalf("%s: selected task is not visible:\n%s", size, s)
	}
}

func manyTasks(n int) []task {
	tasks := make([]task, n)
	for i := range tasks {
		tasks[i] = todo(fmt.Sprintf("task %d", i+1))
	}
	return tasks
}

func TestEverySize(t *testing.T) {
	t.Parallel()
	for _, count := range []int{0, 1, 200} {
		for _, keys := range []string{"", "a", "e", "G", "C", "?", "/k"} {
			a := newApp(t, manyTasks(count)...)
			a.typ(keys)
			for width := 0; width <= 130; width += 3 {
				for height := 0; height <= 50; height += 2 {
					a.resize(width, height)
					checkScreen(t, a.m)
				}
			}
		}
	}
}

func TestBoxSize(t *testing.T) {
	t.Parallel()
	a := newApp(t, manyTasks(1)...)
	a.resize(80, 40)
	if got := a.m.boxWidth(); got != 78 {
		t.Errorf("box width = %d, want 78", got)
	}
	if got := a.m.listRows(); got != minListRows {
		t.Errorf("list rows with one task = %d, want %d", got, minListRows)
	}
	a.resize(300, 40)
	if got := a.m.boxWidth(); got != maxBoxWidth {
		t.Errorf("box width = %d, want %d", got, maxBoxWidth)
	}

	a = newApp(t, manyTasks(15)...)
	a.resize(80, 40)
	if got := a.m.listRows(); got != 15 {
		t.Errorf("list rows with 15 tasks = %d, want 15", got)
	}
}

func TestScrolling(t *testing.T) {
	t.Parallel()
	a := newApp(t, manyTasks(50)...)
	has := func(texts ...string) {
		t.Helper()
		for _, text := range texts {
			if !strings.Contains(screen(a.m), text) {
				t.Fatalf("%q is missing:\n%s", text, screen(a.m))
			}
		}
	}
	rows := a.m.listRows()
	has("> [ ] task 1 ", fmt.Sprintf("↓ %d more", 50-rows))

	a.typ(strings.Repeat("j", rows)) // one past the last visible task
	has(fmt.Sprintf("> [ ] task %d ", rows+1), "↑ 1 more")

	a.typ("G")
	has("> [ ] task 50 ", fmt.Sprintf("↑ %d more", 50-rows))
	a.press(shiftUp)
	has("> [ ] task 50 ")
	a.typ("g")
	has("> [ ] task 1 ")
	a.typ("anew one")
	a.press(enter)
	has("> [ ] new one", "0/51 done")
	a.typ(strings.Repeat("d", 51))
	has("No tasks yet")
}

func TestScrollTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                              string
		offset, cursor, rows, total, want int
	}{
		{"already visible", 5, 7, 10, 50, 5},
		{"above", 5, 2, 10, 50, 2},
		{"below", 5, 15, 10, 50, 6},
		{"no gap after deleting at the end", 40, 44, 10, 45, 35},
		{"everything fits", 3, 4, 10, 5, 0},
		{"empty", 0, 0, 10, 0, 0},
	}
	for _, tt := range tests {
		if got := scrollTo(tt.offset, tt.cursor, tt.rows, tt.total); got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestKeyMappings(t *testing.T) {
	t.Parallel()
	const all = "space toggle • a add • e edit • d delete • u undo • / search • ? help • q quit"
	a := newApp(t)
	a.resize(86, 30)
	if got := ansi.Strip(a.m.keysView()); got != all {
		t.Errorf("wide window: got %q", got)
	}
	for width := 38; width < 86; width++ {
		a.resize(width, 30)
		lines := strings.Split(ansi.Strip(a.m.keysView()), "\n")
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " ")
		}
		got := strings.Join(lines, "\n")
		if !strings.Contains(got, "\n") || strings.ReplaceAll(got, "\n", keySeparator) != all {
			t.Errorf("width %d: got %q", width, got)
		}
	}
}

func TestAwkwardTitles(t *testing.T) {
	t.Parallel()
	titles := []string{
		strings.Repeat("long ", 100),
		strings.Repeat("x", 500),
		strings.Repeat("🎉", 100),
		strings.Repeat("👨‍👩‍👧", 60),
		strings.Repeat("தமிழ்", 60),
		strings.Repeat("漢字", 60),
		"two\nlines\tand a tab",
	}
	for _, title := range titles {
		for _, keys := range []string{"", " ", "e"} {
			a := newApp(t, todo(title), todo("next"))
			a.typ(keys)
			for width := 38; width <= 110; width++ {
				a.resize(width, 24)
				checkScreen(t, a.m)
			}
			if len([]rune(title)) > 100 && keys == "" && !strings.Contains(screen(a.m), "…") {
				t.Errorf("long title should end with …")
			}
		}
	}
}

func TestSaveErrorIsVisible(t *testing.T) {
	t.Parallel()
	for _, width := range []int{38, 60, 100} {
		a := newApp(t, manyTasks(50)...)
		a.m.saveErr = errors.New("open " + strings.Repeat(`C:\folder\`, 20) + "\nAccess is denied")
		a.resize(width, 20)
		checkScreen(t, a.m)
		if a.m.tooSmall() || !strings.Contains(screen(a.m), "Not saved") {
			t.Errorf("width %d: error is not visible:\n%s", width, screen(a.m))
		}
	}
}
