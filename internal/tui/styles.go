// Package tui implements the fullscreen terminal UI of linkrr. Every
// panel, dialog and menu uses rounded borders from lipgloss.
package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary = lipgloss.Color("81")  // soft blue
	colorAccent  = lipgloss.Color("114") // green
	colorDanger  = lipgloss.Color("204") // red
	colorDim     = lipgloss.Color("243")
	colorBorder  = lipgloss.Color("60")
	colorBright  = lipgloss.Color("230")

	// docStyle pads the whole application.
	docStyle = lipgloss.NewStyle().Margin(0, 1)

	// panelStyle is the rounded box shared by every screen and dialog.
	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	// focusedPanelStyle marks the pane that currently owns the keyboard.
	focusedPanelStyle = panelStyle.BorderForeground(colorAccent)

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBright).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	tabStyle       = lipgloss.NewStyle().Foreground(colorDim).Padding(0, 1)
	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBright).
			Background(colorPrimary).
			Padding(0, 1)

	okStyle   = lipgloss.NewStyle().Foreground(colorAccent)
	errStyle  = lipgloss.NewStyle().Foreground(colorDanger)
	dimStyle  = lipgloss.NewStyle().Foreground(colorDim)
	helpStyle = lipgloss.NewStyle().Foreground(colorDim)

	labelStyle         = lipgloss.NewStyle().Foreground(colorPrimary).Width(10)
	focusedLabelStyle  = lipgloss.NewStyle().Foreground(colorBright).Bold(true).Width(10)
	choiceStyle        = lipgloss.NewStyle().Foreground(colorBright)
	previewHeaderStyle = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true)
)
