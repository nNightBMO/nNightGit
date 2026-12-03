package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// nav returns a command that switches screens.
func nav(screen screenID, data any) tea.Cmd {
	return func() tea.Msg {
		return navigateMsg{screen: screen, data: data}
	}
}

// joinLines renders lines, naively clipping overlong plain-text lines.
func joinLines(lines []string, w int) string {
	if w < 20 {
		w = 80
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if !strings.Contains(l, "\x1b") && len([]rune(l)) > w {
			r := []rune(l)
			out[i] = string(r[:w-1]) + "…"
			continue
		}
		out[i] = l
	}
	return strings.Join(out, "\n")
}

// center places content in the middle of the terminal.
func center(s string, w, h int) string {
	return lipglossPlace(s, w, h)
}
