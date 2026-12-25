package main

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	sysclip "github.com/atotto/clipboard"
)

// These limits protect against pasting a huge file by accident.
const (
	maxPaste      = 1000    // tasks
	maxPasteBytes = 1 << 20 // 1 MB
)

// clipboard lets tests use a fake instead of the real system clipboard.
type clipboard interface {
	read() (string, error)
	write(text string) error
}

type systemClipboard struct{}

func (systemClipboard) read() (string, error)   { return sysclip.ReadAll() }
func (systemClipboard) write(text string) error { return sysclip.WriteAll(text) }

// copiedMsg reports that writing text to the clipboard finished.
type copiedMsg struct {
	text string
	err  error
}

// clipboardMsg carries the text that was read from the clipboard.
type clipboardMsg struct {
	text string
	err  error
}

// copyTasks puts tasks on the clipboard as text, one per line.
func (m model) copyTasks(tasks ...task) (model, tea.Cmd) {
	m.copied = formatTasks(tasks)
	m.notice = "Copied " + countTasks(len(tasks))
	if m.copying {
		return m, nil // handleCopied starts the next write
	}
	return m.startCopy()
}

func (m model) startCopy() (model, tea.Cmd) {
	m.copying = true
	clip, text := m.clip, m.copied
	return m, func() tea.Msg {
		return copiedMsg{text: text, err: clip.write(text)}
	}
}

// handleCopied runs when a clipboard write finishes.
func (m model) handleCopied(msg copiedMsg) (model, tea.Cmd) {
	m.copying = false
	if m.copied != msg.text {
		return m.startCopy() // something else was copied in the meantime
	}
	if msg.err != nil {
		m.notice = "No system clipboard: copied inside this app only"
	} else {
		m.copied = "" // the system clipboard has it now
	}
	return m.quitIfDone()
}

func (m model) cutSelected() (model, tea.Cmd) {
	m, copyCmd := m.copyTasks(m.tasks[m.cursor])
	m, saveCmd := m.deleteSelected()
	m.notice = "Cut 1 task (p to paste)"
	return m, tea.Batch(saveCmd, copyCmd)
}

// paste adds the tasks on the clipboard below the cursor.
func (m model) paste() (model, tea.Cmd) {
	if m.copied != "" {
		return m.pasteText(m.copied)
	}
	clip := m.clip
	return m, func() tea.Msg {
		text, err := clip.read()
		return clipboardMsg{text: text, err: err}
	}
}

func (m model) handleClipboard(msg clipboardMsg) (model, tea.Cmd) {
	if msg.err != nil {
		m.notice = "Can't read the clipboard"
		return m, nil
	}
	return m.pasteText(msg.text)
}

// pasteText turns each line of text into a task below the cursor.
func (m model) pasteText(text string) (model, tea.Cmd) {
	pasted, ok := parseTasks(text)
	if !ok {
		m.notice = fmt.Sprintf("Too much to paste (limit: %d)", maxPaste)
		return m, nil
	}
	if len(pasted) == 0 {
		m.notice = "Nothing to paste"
		return m, nil
	}

	at := min(m.cursor+1, len(m.tasks))
	cursor := at
	if m.mode != modeList {
		// Reading the clipboard took a moment and the user moved on, for
		// example to editing. Don't change which task they are working on.
		cursor = m.cursor
	}
	m.notice = "Pasted " + countTasks(len(pasted))
	return m.apply(slices.Concat(m.tasks[:at], pasted, m.tasks[at:]), cursor)
}

func formatTasks(tasks []task) string {
	lines := make([]string, len(tasks))
	for i, t := range tasks {
		lines[i] = checkbox(t.Done) + oneLine(t.Title)
	}
	return strings.Join(lines, "\n")
}

// parseTasks reads one task per line. It understands its own format, and
// lists from other apps like "- [x] title", "* title" or plain lines.
// ok is false if the text is over one of the paste limits.
func parseTasks(text string) (tasks []task, ok bool) {
	if len(text) > maxPasteBytes {
		return nil, false
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(oneLine(line))
		if rest, found := strings.CutPrefix(line, "- "); found {
			line = strings.TrimSpace(rest)
		} else if rest, found := strings.CutPrefix(line, "* "); found {
			line = strings.TrimSpace(rest)
		}

		done := false
		if rest, found := strings.CutPrefix(line, "[ ]"); found {
			line = rest
		} else if len(line) >= 3 && strings.EqualFold(line[:3], "[x]") {
			line, done = line[3:], true
		}

		title := strings.TrimSpace(strings.ToValidUTF8(line, "�"))
		if title == "" {
			continue
		}
		if len(tasks) == maxPaste {
			return nil, false
		}
		tasks = append(tasks, task{Title: title, Done: done})
	}
	return tasks, true
}
