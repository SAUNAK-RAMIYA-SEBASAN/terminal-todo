package main

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// task fields start with a capital so the json package can see them.
type task struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// mode decides what the keys do.
type mode int

const (
	modeList     mode = iota // browsing the list
	modeAdd                  // typing a new task
	modeEdit                 // changing the selected task's title
	modeSearch               // typing a search
	modeClearAll             // asking before deleting everything
	modeHelp                 // reading the help screen
)

// savedMsg reports that a save finished. err is nil if it worked.
type savedMsg struct {
	version int
	err     error
}

// model holds all the state of the app. Only Update changes it.
type model struct {
	// tasks is never modified in place. Every change builds a new slice, so
	// undo history and background saves can safely share the old ones.
	tasks  []task
	cursor int // index of the selected task
	mode   mode
	input  textinput.Model // ready-made text box from Bubbles
	notice string          // short message, shown until the next key press

	width      int // terminal size, sent by Bubble Tea
	height     int
	rows       int // height of the list, or 0 if the window is too small
	offset     int // index of the first visible task
	helpOffset int // index of the first visible help line

	query       string // current search, or ""
	searchStart int    // where the cursor was before searching

	undo []snapshot // newest last
	redo []snapshot

	clip    clipboard
	copied  string // text that is not on the system clipboard (yet)
	copying bool   // a clipboard write is running

	store    *store
	version  int   // goes up by one with every change
	saved    int   // newest version known to be on disk
	saving   bool  // a save is running
	quitting bool  // quit as soon as everything is saved
	saveErr  error // why the last save failed, or nil
}

func newModel(st *store, clip clipboard, tasks []task) model {
	return model{store: st, clip: clip, tasks: tasks, input: textinput.New()}
}

func (m model) Init() tea.Cmd {
	return nil
}

// Update handles an event, then makes sure the result fits on the screen.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	return next.fitToScreen(), cmd
}

// handle deals with events that matter in every mode, then passes the rest on.
func (m model) handle(msg tea.Msg) (model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case savedMsg:
		return m.handleSaved(msg)
	case copiedMsg:
		return m.handleCopied(msg)
	case clipboardMsg:
		return m.handleClipboard(msg)
	case tea.PasteMsg:
		if m.mode == modeList {
			return m.pasteText(msg.Content)
		}
	case tea.KeyPressMsg:
		m.notice = ""
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
	}

	switch m.mode {
	case modeList:
		return m.updateList(msg)
	case modeClearAll:
		return m.updateClearAll(msg)
	case modeHelp:
		return m.updateHelp(msg)
	default:
		return m.updateInput(msg)
	}
}

// updateList handles keys while browsing the list.
func (m model) updateList(msg tea.Msg) (model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	// These keys work even when the list is empty.
	switch key.String() {
	case "q":
		return m.quit()
	case "a":
		return m.openInput(modeAdd, "What needs doing?", "")
	case "p":
		return m.paste()
	case "u":
		return m.undoChange()
	case "ctrl+r":
		return m.redoChange()
	case "?":
		m.mode, m.helpOffset = modeHelp, 0
		return m, nil
	case "esc":
		m.query = ""
		return m, nil
	}
	if len(m.tasks) == 0 {
		return m, nil
	}

	selected := m.tasks[m.cursor]
	switch key.String() {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.tasks)-1)
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.tasks) - 1
	case "shift+up", "K":
		return m.moveTask(-1)
	case "shift+down", "J":
		return m.moveTask(1)
	case "space", "enter":
		selected.Done = !selected.Done
		return m.replaceSelected(selected)
	case "e":
		return m.openInput(modeEdit, "", selected.Title)
	case "d":
		return m.deleteSelected()
	case "c":
		return m.clearCompleted()
	case "C":
		m.mode = modeClearAll
	case "y":
		return m.copyTasks(selected)
	case "Y":
		return m.copyTasks(m.tasks...)
	case "x":
		return m.cutSelected()
	case "/":
		m.query, m.searchStart = "", m.cursor
		return m.openInput(modeSearch, "Search tasks", "")
	case "n":
		return m.nextMatch(1), nil
	case "N":
		return m.nextMatch(-1), nil
	}
	return m, nil
}

// apply makes a change: it remembers the old tasks for undo, switches to the
// new ones and saves. tasks must be a new slice.
func (m model) apply(tasks []task, cursor int) (model, tea.Cmd) {
	m.undo = trimHistory(append(m.undo, m.snapshot()))
	m.redo = nil
	m.tasks, m.cursor = tasks, cursor
	return m.changed()
}

func (m model) replaceSelected(t task) (model, tea.Cmd) {
	tasks := slices.Clone(m.tasks)
	tasks[m.cursor] = t
	return m.apply(tasks, m.cursor)
}

// moveTask swaps the selected task with its neighbor and keeps it selected.
// step is -1 for up and 1 for down.
func (m model) moveTask(step int) (model, tea.Cmd) {
	target := m.cursor + step
	if target < 0 || target >= len(m.tasks) {
		return m, nil
	}
	tasks := slices.Clone(m.tasks)
	tasks[m.cursor], tasks[target] = tasks[target], tasks[m.cursor]
	return m.apply(tasks, target)
}

func (m model) deleteSelected() (model, tea.Cmd) {
	tasks := slices.Concat(m.tasks[:m.cursor], m.tasks[m.cursor+1:])
	// Deleting the last row would leave the cursor past the end.
	return m.apply(tasks, max(0, min(m.cursor, len(tasks)-1)))
}

// clearCompleted deletes every done task and keeps the cursor near its place.
func (m model) clearCompleted() (model, tea.Cmd) {
	done := m.countDone()
	if done == 0 {
		m.notice = "No completed tasks"
		return m, nil
	}
	tasks := make([]task, 0, len(m.tasks)-done)
	cursor := 0
	for i, t := range m.tasks {
		if t.Done {
			continue
		}
		if i < m.cursor {
			cursor++
		}
		tasks = append(tasks, t)
	}
	m.notice = "Cleared " + countTasks(done) + " (u to undo)"
	return m.apply(tasks, max(0, min(cursor, len(tasks)-1)))
}

// updateClearAll deletes everything on y. Any other key cancels.
func (m model) updateClearAll(msg tea.Msg) (model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	m.mode = modeList
	if key.String() != "y" {
		return m, nil
	}
	m.notice = "Cleared " + countTasks(len(m.tasks)) + " (u to undo)"
	return m.apply([]task{}, 0)
}

func (m model) updateHelp(msg tea.Msg) (model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "up", "k":
		m.helpOffset--
	case "down", "j":
		m.helpOffset++
	case "?", "esc", "q", "enter":
		m.mode = modeList
	}
	return m, nil // fitToScreen keeps helpOffset in range
}

// updateInput handles events while typing in the text box.
func (m model) updateInput(msg tea.Msg) (model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			return m.submitInput()
		case "esc":
			if m.mode == modeSearch {
				m.query, m.cursor = "", m.searchStart
			}
			return m.closeInput(), nil
		}
	}

	// Anything else (letters, backspace, cursor blink) goes to the text box.
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == modeSearch {
		m = m.searchFor(m.input.Value())
	}
	return m, cmd
}

// submitInput adds or edits a task, or keeps the search. A blank title
// changes nothing.
func (m model) submitInput() (model, tea.Cmd) {
	title := strings.TrimSpace(m.input.Value())
	from := m.mode
	m = m.closeInput()

	switch {
	case title == "" || from == modeSearch:
		return m, nil
	case from == modeEdit:
		t := m.tasks[m.cursor]
		if t.Title == title {
			return m, nil // nothing changed, so nothing to save
		}
		t.Title = title
		return m.replaceSelected(t)
	default:
		tasks := slices.Concat(m.tasks, []task{{Title: title}})
		return m.apply(tasks, len(tasks)-1)
	}
}

// openInput shows the text box, filled with value.
func (m model) openInput(mode mode, placeholder, value string) (model, tea.Cmd) {
	m.mode = mode
	m.input.Placeholder = placeholder
	m.input.SetValue(value)
	m.input.CursorEnd()
	cmd := m.input.Focus()
	return m, cmd
}

// closeInput clears the text box and goes back to the list.
func (m model) closeInput() model {
	m.mode = modeList
	m.input.Reset()
	m.input.Blur()
	return m
}

// changed saves the tasks. Undo, redo and apply are the only callers, and
// every change to the tasks goes through one of them.
func (m model) changed() (model, tea.Cmd) {
	m.version++
	if m.saving {
		return m, nil // handleSaved starts the next save
	}
	return m.startSave()
}

// startSave saves the tasks in the background.
func (m model) startSave() (model, tea.Cmd) {
	m.saving = true
	st, version, tasks := m.store, m.version, m.tasks
	return m, func() tea.Msg {
		return savedMsg{version: version, err: st.save(version, tasks)}
	}
}

// handleSaved runs when a save finishes.
func (m model) handleSaved(msg savedMsg) (model, tea.Cmd) {
	m.saving = false
	m.saveErr = msg.err
	if msg.err == nil {
		m.saved = msg.version
	}
	if m.version > msg.version {
		return m.startSave() // more changes were made during the save
	}
	return m.quitIfDone()
}

// quit waits for running saves and copies. Quitting again, or after a failed
// save, exits right away so the user is never stuck.
func (m model) quit() (model, tea.Cmd) {
	if (m.saving || m.copying) && !m.quitting {
		m.quitting = true
		return m, nil
	}
	return m, tea.Quit
}

// quitIfDone finishes a quit that was waiting for background work.
func (m model) quitIfDone() (model, tea.Cmd) {
	if !m.quitting || m.saving || m.copying {
		return m, nil
	}
	if m.saveErr != nil {
		m.quitting = false // stay open and show the error
		return m, nil
	}
	return m, tea.Quit
}

// saveRemaining saves changes that are not on disk yet, after the app stops.
func (m model) saveRemaining() error {
	if m.version == m.saved {
		return nil
	}
	return m.store.save(m.version, m.tasks)
}

func (m model) countDone() int {
	count := 0
	for _, t := range m.tasks {
		if t.Done {
			count++
		}
	}
	return count
}

func countTasks(n int) string {
	if n == 1 {
		return "1 task"
	}
	return fmt.Sprintf("%d tasks", n)
}
