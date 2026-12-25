package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const maxErrorLines = 3

// helpLines is the content of the help screen: a key and what it does.
var helpLines = [][2]string{
	{"↑/k  ↓/j", "select"},
	{"g  G", "first / last"},
	{"shift+↑/↓", "move task (or K J)"},
	{"space", "toggle (or enter)"},
	{"a", "add"},
	{"e", "edit"},
	{"d", "delete"},
	{"u", "undo"},
	{"ctrl+r", "redo"},
	{"y", "copy task"},
	{"Y", "copy all"},
	{"x", "cut"},
	{"p", "paste below"},
	{"c", "clear completed"},
	{"C", "clear all"},
	{"/", "search"},
	{"n  N", "next / previous"},
	{"esc", "end search"},
	{"q", "quit (or ctrl+c)"},
}

// View draws the box in the center of the window. It only reads the model.
func (m model) View() tea.View {
	content := ansi.Truncate("Window too small", m.width, "")
	if !m.tooSmall() {
		content = m.boxView()
	}

	v := tea.NewView(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content))
	v.AltScreen = true // full screen, like vim
	return v
}

// boxView stacks the sections. The lines around the list are blank, or show
// how many rows are hidden.
func (m model) boxView() string {
	offset, rowView := m.offset, m.taskView
	if m.mode == modeHelp {
		offset, rowView = m.helpOffset, m.helpLineView
	}
	total := m.contentRows()

	rows := make([]string, m.rows) // unused rows stay empty
	for row := range rows {
		if i := offset + row; i < total {
			rows[row] = rowView(i)
		}
	}
	if total == 0 {
		rows[0] = subtleStyle.Render("No tasks yet. Press a to add.")
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		m.headerView(),
		moreView("↑", offset),
		strings.Join(rows, "\n"),
		moreView("↓", total-offset-m.rows),
		m.footerView(),
	)
	return boxStyle.Width(m.boxWidth()).Render(content)
}

// headerView is always one line. If there is no room for both, a notice
// replaces the progress.
func (m model) headerView() string {
	if m.mode == modeHelp {
		return titleStyle.Render("Help")
	}
	title := titleStyle.Render("My tasks")
	progress := fmt.Sprintf("  %d/%d done", m.countDone(), len(m.tasks))
	status := m.notice
	if status == "" {
		status = m.searchStatus()
	}
	if status != "" {
		status = "  " + status
	}

	room := m.contentWidth() - lipgloss.Width(title)
	if lipgloss.Width(progress+status) > room {
		progress = ""
	}
	return title + subtleStyle.Render(progress) + selectedStyle.Render(ansi.Truncate(status, room, "…"))
}

func moreView(arrow string, hidden int) string {
	if hidden <= 0 {
		return ""
	}
	return subtleStyle.Render(fmt.Sprintf("%s %d more", arrow, hidden))
}

func checkbox(done bool) string {
	if done {
		return "[x] "
	}
	return "[ ] "
}

func (m model) taskView(i int) string {
	t := m.tasks[i]
	pointer, check := "  ", checkbox(t.Done)
	room := m.contentWidth() - lipgloss.Width(pointer+check)
	title := ansi.Truncate(oneLine(t.Title), room, "…")

	selected := i == m.cursor
	if selected {
		pointer = selectedStyle.Render("> ")
	}
	switch {
	case t.Done:
		title = doneStyle.Styled(title)
	case selected:
		title = selectedStyle.Render(title)
	}
	return pointer + check + title
}

func (m model) helpLineView(i int) string {
	return selectedStyle.Width(11).Render(helpLines[i][0]) + helpLines[i][1]
}

func (m model) footerView() string {
	if m.saveErr != nil {
		return lipgloss.JoinVertical(lipgloss.Left, m.errorView(), "", m.keysView())
	}
	return m.keysView()
}

func (m model) errorView() string {
	text := ansi.Wrap("Not saved: "+oneLine(m.saveErr.Error()), m.contentWidth(), "")
	lines := strings.Split(text, "\n")
	return errorStyle.Render(strings.Join(lines[:min(len(lines), maxErrorLines)], "\n"))
}

// keysView shows the most useful keys for the current mode.
func (m model) keysView() string {
	switch m.mode {
	case modeAdd:
		return m.inputView("New task", "enter save", "esc cancel")
	case modeEdit:
		return m.inputView("Edit task", "enter save", "esc cancel")
	case modeSearch:
		return m.inputView("Search", "enter done", "esc cancel")
	case modeClearAll:
		question := errorStyle.Render("Delete all " + countTasks(len(m.tasks)) + "?")
		return lipgloss.JoinVertical(lipgloss.Left, question, m.keyLine("y yes", "any other key no"))
	case modeHelp:
		return m.keyLine("↑/↓ scroll", "esc close")
	default:
		return m.keyLine("space toggle", "a add", "e edit", "d delete",
			"u undo", "/ search", "? help", "q quit")
	}
}

func (m model) keyLine(keys ...string) string {
	return subtleStyle.Render(wrapKeys(m.contentWidth(), keys...))
}

func (m model) inputView(label string, keys ...string) string {
	return lipgloss.JoinVertical(lipgloss.Left, label, m.input.View(), "", m.keyLine(keys...))
}
