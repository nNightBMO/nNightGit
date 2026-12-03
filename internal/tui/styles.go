package tui

import "github.com/charmbracelet/lipgloss"

// nNightGit color palette.
var (
	accent    = lipgloss.Color("#8B7CF8") // violet
	accentDim = lipgloss.Color("#4C4683")
	green     = lipgloss.Color("#4ADE80")
	red       = lipgloss.Color("#F87171")
	yellow    = lipgloss.Color("#FBBF24")
	cyan      = lipgloss.Color("#38BDF8")
	dim       = lipgloss.Color("#6B7280")
	fg        = lipgloss.Color("#E5E7EB")
	white     = lipgloss.Color("#FFFFFF")
	panelBg   = lipgloss.Color("#171526")
)

var (
	appTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	accentText    = lipgloss.NewStyle().Foreground(accent)
	headerStyle   = lipgloss.NewStyle().Foreground(fg)
	contextStyle  = lipgloss.NewStyle().Foreground(dim)
	helpStyle     = lipgloss.NewStyle().Foreground(dim)
	keyStyle      = lipgloss.NewStyle().Foreground(cyan)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(white).Background(accent).Padding(0, 1)
	cursorGlyph   = lipgloss.NewStyle().Foreground(accent).Bold(true)
	okStyle       = lipgloss.NewStyle().Foreground(green)
	errStyle      = lipgloss.NewStyle().Foreground(red)
	warnStyle     = lipgloss.NewStyle().Foreground(yellow)
	dimStyle      = lipgloss.NewStyle().Foreground(dim)
	labelStyle    = lipgloss.NewStyle().Foreground(dim).Width(14)
	panelStyle    = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accentDim).
			Padding(0, 1)
	checkedStyle   = lipgloss.NewStyle().Foreground(green)
	uncheckedStyle = lipgloss.NewStyle().Foreground(dim)
	sectionStyle   = lipgloss.NewStyle().Bold(true).Foreground(accent).MarginTop(1)
	tagStyle       = lipgloss.NewStyle().Foreground(white).Background(accentDim).Padding(0, 1).MarginRight(1)
)

// header renders the standard top bar: title, screen name, context on the right.
func (a *App) header(title, right string) string {
	left := appTitleStyle.Render("nNightGit") + dimStyle.Render(" · ") + headerStyle.Render(title)
	if right != "" {
		return lipgloss.JoinHorizontal(lipgloss.Top, left,
			lipgloss.NewStyle().Width(a.contentWidth()-lipgloss.Width(left)).Render(""),
			contextStyle.Render(right))
	}
	return left
}

// footer renders the key-help line.
func (a *App) footer(keys string) string {
	return helpStyle.Render(keys)
}

func (a *App) contentWidth() int {
	if a.width < 20 {
		return 80
	}
	return a.width
}

// bodyHeight is the vertical space available for screen content.
func (a *App) bodyHeight() int {
	if a.height < 6 {
		return 20
	}
	return a.height - 2 // header + footer
}
