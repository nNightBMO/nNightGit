package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// lipglossPlace is a thin wrapper around lipgloss.Place.
func lipglossPlace(s string, w, h int) string {
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, s)
}

// countGlyphs returns the rune count ignoring ANSI escapes.
func countGlyphs(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			continue
		}
		n++
	}
	return n
}

// clipANSI truncates a string to n visible runes (ANSI-safe).
func clipANSI(s string, n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	visible := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			b.WriteRune(r)
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			b.WriteRune(r)
			continue
		}
		if visible >= n {
			return b.String()
		}
		b.WriteRune(r)
		visible++
	}
	return b.String()
}
