package main

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// These limits keep undo from using more and more memory.
const (
	maxUndoSteps = 100
	maxUndoRows  = 50_000 // total tasks in all undo steps together
)

// snapshot is the list as it was at one moment.
type snapshot struct {
	tasks  []task
	cursor int
}

func (m model) snapshot() snapshot {
	return snapshot{tasks: m.tasks, cursor: m.cursor}
}

func (m model) undoChange() (model, tea.Cmd) {
	if len(m.undo) == 0 {
		m.notice = "Nothing to undo"
		return m, nil
	}
	last := len(m.undo) - 1
	m.redo = append(m.redo, m.snapshot())
	m.tasks, m.cursor = m.undo[last].tasks, m.undo[last].cursor
	m.undo = m.undo[:last]
	m.notice = "Undone (ctrl+r to redo)"
	return m.changed()
}

func (m model) redoChange() (model, tea.Cmd) {
	if len(m.redo) == 0 {
		m.notice = "Nothing to redo"
		return m, nil
	}
	last := len(m.redo) - 1
	m.undo = append(m.undo, m.snapshot())
	m.tasks, m.cursor = m.redo[last].tasks, m.redo[last].cursor
	m.redo = m.redo[:last]
	m.notice = "Redone"
	return m.changed()
}

// trimHistory drops the oldest steps once a limit is reached. The newest step
// always stays, so the last change can be undone however long the list is.
func trimHistory(history []snapshot) []snapshot {
	rows := 0
	for i := len(history) - 1; i >= 0; i-- {
		steps := len(history) - i
		rows += len(history[i].tasks)
		if steps > maxUndoSteps || (steps > 1 && rows > maxUndoRows) {
			return slices.Delete(history, 0, i+1)
		}
	}
	return history
}
