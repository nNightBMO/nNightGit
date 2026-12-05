package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	git "github.com/nNightBMO/ngit/internal/git"
	"github.com/nNightBMO/ngit/internal/ops"
)

type statusData struct {
	branch   string
	upstream string
	remote   string
	remoteOK bool
	last     string
	ahead    int
	behind   int
	upOK     bool
	changes  []git.Change
	err      error
}

type statusLoadedMsg struct{ data statusData }

type statusModel struct {
	app     *App
	data    statusData
	loaded  bool
	loading bool
	cursor  int
	offset  int
}

func newStatusModel(a *App) *statusModel { return &statusModel{app: a} }

func (m *statusModel) onShow() tea.Cmd {
	if m.app.repoRoot == "" {
		return nil
	}
	m.loading = true
	root := m.app.repoRoot
	return func() tea.Msg {
		var d statusData
		d.branch, _ = git.Branch(root)
		if up, err := git.Upstream(root); err == nil {
			d.upstream = up
		}
		if url, err := git.RemoteURL(root, "origin"); err == nil {
			d.remote, d.remoteOK = url, true
		}
		d.ahead, d.behind, d.upOK, _ = git.AheadBehind(root)
		if h, s, date, err := git.LastCommit(root); err == nil {
			day := date
			if len(day) > 10 {
				day = day[:10]
			}
			d.last = h + " " + s + " (" + day + ")"
		} else {
			d.last = "no commits yet"
		}
		changes, err := git.Status(root)
		d.err = err
		d.changes = changes
		return statusLoadedMsg{data: d}
	}
}

func (m *statusModel) inputFocused() bool { return false }

func (m *statusModel) helpText() string {
	return "u commit & push (ngit update) · p push only · f select files · r refresh · esc home"
}

func (m *statusModel) Init() tea.Cmd { return nil }

func (m *statusModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case statusLoadedMsg:
		m.data = msg.data
		m.loaded = true
		m.loading = false
		return m, nil

	case tea.KeyMsg:
		root := m.app.repoRoot
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.data.changes)-1 {
				m.cursor++
			}
		case "u":
			if root == "" {
				return m, nil
			}
			return m, nav(screenLog, logJob{
				title:  "ngit update",
				fn:     func(emit func(string)) error { return ops.Update(root, "", false, emit) },
				origin: screenStatus,
			})
		case "p":
			if root == "" {
				return m, nil
			}
			return m, nav(screenLog, logJob{
				title:  "ngit push",
				fn:     func(emit func(string)) error { return ops.Push(root, emit) },
				origin: screenStatus,
			})
		case "f":
			if root == "" {
				return m, nil
			}
			return m, nav(screenFiles, screenID(screenStatus))
		case "r":
			return m, m.onShow()
		case "esc":
			return m, nav(screenHome, nil)
		}
	}
	return m, nil
}

func (m *statusModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	if a.repoRoot == "" {
		lines := []string{
			a.header("Status", ""),
			"",
			"  No repository open.",
			"",
			"  Open one from the home screen, or run",
			"  " + keyStyle.Render("ngit init") + " / " + keyStyle.Render("ngit create") + " in a project directory.",
		}
		return lipgloss.JoinVertical(lipgloss.Left, joinLines(lines, w),
			strings.Repeat("\n", max(0, a.height-len(lines)-1)),
			m.app.footer("esc back · ? help"))
	}

	right := dimStyle.Render(a.repoRoot)
	if m.loading && !m.loaded {
		right = dimStyle.Render("loading…")
	}
	lines := []string{a.header("Status", right), ""}

	d := m.data
	branchLine := "Branch:  " + accentText.Render(d.branch)
	if d.upOK {
		branchLine += dimStyle.Render(" → " + d.upstream)
		if d.ahead > 0 || d.behind > 0 {
			branchLine += warnStyle.Render(fmt.Sprintf(" (↑%d ↓%d)", d.ahead, d.behind))
		}
	} else {
		branchLine += dimStyle.Render(" (no upstream)")
	}
	lines = append(lines, branchLine)
	if d.remoteOK {
		lines = append(lines, dimStyle.Render("Remote:  ")+d.remote)
	} else {
		lines = append(lines, dimStyle.Render("Remote:  (none — run 'ngit create' to add one)"))
	}
	lines = append(lines, dimStyle.Render("Last:    ")+d.last)
	lines = append(lines, "")

	if d.err != nil {
		lines = append(lines, errStyle.Render("  ✗ "+d.err.Error()))
	} else if len(d.changes) == 0 {
		lines = append(lines, okStyle.Render("  ✓ Working tree clean — everything is committed and pushed."))
	} else {
		staged, unstaged, untracked := 0, 0, 0
		for _, c := range d.changes {
			switch {
			case c.Untracked():
				untracked++
			case c.Staged():
				staged++
			default:
				unstaged++
			}
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  %d staged · %d unstaged · %d untracked",
			staged, unstaged, untracked)), "")

		listHeight := h - 11
		if listHeight < 3 {
			listHeight = 3
		}
		if m.cursor < m.offset {
			m.offset = m.cursor
		}
		if m.cursor >= m.offset+listHeight {
			m.offset = m.cursor - listHeight + 1
		}
		end := m.offset + listHeight
		if end > len(d.changes) {
			end = len(d.changes)
		}
		for i := m.offset; i < end; i++ {
			c := d.changes[i]
			code := string([]byte{c.X, c.Y})
			name := c.Path
			if c.Origin != "" {
				name = c.Origin + " → " + c.Path
			}
			line := fmt.Sprintf("  %s %s", colorCode(code), name)
			if i == m.cursor {
				line = "  " + selectedStyle.Render(code+" "+name)
			}
			lines = append(lines, line)
		}
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("u update (commit+push) · p push · f files · r refresh · esc back · ? help"))
}

func colorCode(code string) string {
	st := dimStyle
	if strings.TrimSpace(code) == "??" {
		return uncheckedStyle.Render(code)
	}
	if strings.ContainsAny(code, "AMDR") {
		st = okStyle
	}
	if strings.ContainsAny(code, "U") {
		st = errStyle
	}
	return st.Render(code)
}
