package main

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

const (
	maxBoxWidth     = 100 // wider than this looks stretched
	sideMargin      = 1   // empty columns on each side of the box
	minContentWidth = 30  // narrower than this is not usable
	minListRows     = 8   // keeps the box a nice size with few tasks
	spacerRows      = 2   // the lines above and below the list
	keySeparator    = " • "
)

// boxWidth is the width of the box, including its border and padding.
func (m model) boxWidth() int {
	return min(maxBoxWidth, m.width-2*sideMargin)
}

// contentWidth is the space for text inside the box.
func (m model) contentWidth() int {
	return m.boxWidth() - boxStyle.GetHorizontalFrameSize()
}

// listRows is the height of the list. It grows with its content, but never
// below minListRows or above the space that is available. It is 0 if the
// window has no room for a usable box.
func (m model) listRows() int {
	if m.contentWidth() < minContentWidth {
		return 0
	}
	const headerRows = 1
	available := m.height - boxStyle.GetVerticalFrameSize() - spacerRows -
		headerRows - lipgloss.Height(m.footerView())
	return max(0, min(max(m.contentRows(), minListRows), available))
}

// contentRows is how many rows there are to show, visible or not.
func (m model) contentRows() int {
	if m.mode == modeHelp {
		return len(helpLines)
	}
	return len(m.tasks)
}

func (m model) tooSmall() bool {
	return m.rows == 0
}

// fitToScreen updates everything that depends on the window size.
func (m model) fitToScreen() model {
	m.rows = m.listRows()
	if m.tooSmall() {
		return m // nothing is drawn, so there is nothing to fit
	}

	// Leave room for the "> " prompt and the cursor at the end.
	inputWidth := m.contentWidth() - lipgloss.Width(m.input.Prompt) - 1
	if m.input.Width() != inputWidth {
		m.input.SetWidth(inputWidth)
		m.input.SetCursor(m.input.Position()) // scroll the text to fit
	}

	if m.mode == modeHelp {
		m.helpOffset = max(0, min(m.helpOffset, len(helpLines)-m.rows))
		return m
	}
	m.offset = scrollTo(m.offset, m.cursor, m.rows, len(m.tasks))
	return m
}

// scrollTo moves offset just enough to show the cursor, without leaving
// empty rows at the end of a long list.
func scrollTo(offset, cursor, rows, total int) int {
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	return max(0, min(offset, total-rows))
}

// wrapKeys puts as many key mappings on each line as fit, and only breaks
// between them.
func wrapKeys(width int, keys ...string) string {
	var lines []string
	line := ""
	for _, key := range keys {
		switch {
		case line == "":
			line = key
		case lipgloss.Width(line+keySeparator+key) <= width:
			line += keySeparator + key
		default:
			lines = append(lines, line)
			line = key
		}
	}
	return strings.Join(append(lines, line), "\n")
}

// oneLine replaces line breaks and other control characters with spaces, so
// the text can't break the layout.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
