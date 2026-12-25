package main

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Colors are named by purpose, so the theme can be changed in one place.
var (
	accent = lipgloss.Color("#7D56F4")
	subtle = lipgloss.Color("#888888")
	white  = lipgloss.Color("#FFFFFF")
	danger = lipgloss.Color("#FF5555")
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(accent).
			Padding(0, 1)

	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	subtleStyle   = lipgloss.NewStyle().Foreground(subtle)
	errorStyle    = lipgloss.NewStyle().Foreground(danger)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(1, 2)
)

// doneStyle is not a Lip Gloss style because Lip Gloss strikes through one
// character at a time, which breaks scripts like Tamil and joined emoji.
var doneStyle = ansi.Style{}.ForegroundColor(subtle).Strikethrough(true)
