package main

import (
	"fmt"
	"strings"
)

// matches reports whether a task contains the search, ignoring case.
func matches(t task, query string) bool {
	return strings.Contains(strings.ToLower(t.Title), strings.ToLower(query))
}

// searchFor jumps to the first match at or below where the search started.
// Without a match the cursor goes back there.
func (m model) searchFor(text string) model {
	m.query = strings.TrimSpace(text)
	m.cursor = m.searchStart
	if m.query == "" {
		return m
	}
	for i := range m.tasks {
		at := (m.searchStart + i) % len(m.tasks)
		if matches(m.tasks[at], m.query) {
			m.cursor = at
			break
		}
	}
	return m
}

// nextMatch jumps to the next match, or the previous one if step is -1. It
// continues from the other end of the list.
func (m model) nextMatch(step int) model {
	if m.query == "" {
		m.notice = "Press / to search first"
		return m
	}
	total := len(m.tasks)
	for i := 1; i <= total; i++ {
		at := (m.cursor + step*i + total) % total
		if matches(m.tasks[at], m.query) {
			m.cursor = at
			break
		}
	}
	return m
}

// searchStatus describes the search, for example `"milk" 2/5`.
func (m model) searchStatus() string {
	if m.query == "" {
		return ""
	}
	count, position := 0, 0
	for i, t := range m.tasks {
		if matches(t, m.query) {
			count++
			if i == m.cursor {
				position = count
			}
		}
	}
	switch {
	case count == 0:
		return fmt.Sprintf("%q not found", m.query)
	case position == 0:
		return fmt.Sprintf("%q %d found", m.query, count)
	default:
		return fmt.Sprintf("%q %d/%d", m.query, position, count)
	}
}
