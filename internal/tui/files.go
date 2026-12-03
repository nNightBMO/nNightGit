package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nNightBMO/ngit/internal/ignore"
)

type fileNode struct {
	rel      string
	isDir    bool
	depth    int
	included bool
	tracked  bool
}

type analyzedMsg struct {
	root string
	st   *ignore.State
	err  error
}

type filesModel struct {
	app  *App
	root string
	st   *ignore.State

	loading  bool
	err      string
	notice   string
	nodes    []fileNode
	cursor   int
	offset   int
	expanded map[string]bool
	back     screenID
	built    bool
}

func newFilesModel(a *App) *filesModel {
	return &filesModel{app: a, expanded: map[string]bool{}, back: screenHome}
}

func (m *filesModel) onShow() tea.Cmd {
	if m.app.repoRoot == "" {
		return nil
	}
	if m.root != m.app.repoRoot {
		m.root = m.app.repoRoot
		m.st = nil
		m.built = false
		m.expanded = map[string]bool{}
	}
	if m.st == nil && !m.loading {
		return m.analyzeCmd()
	}
	return nil
}

func (m *filesModel) analyzeCmd() tea.Cmd {
	root := m.root
	m.loading = true
	m.err = ""
	return func() tea.Msg {
		st, err := ignore.Analyze(root)
		return analyzedMsg{root: root, st: st, err: err}
	}
}

func (m *filesModel) inputFocused() bool { return false }

func (m *filesModel) helpText() string {
	return "space include/exclude the file · enter/l expand · h collapse or go up · " +
		"j/k move · g/G top/bottom · r rescan · esc back"
}

func (m *filesModel) Init() tea.Cmd { return nil }

func (m *filesModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case analyzedMsg:
		if msg.root != m.root {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		cursorRel := ""
		if m.cursor >= 0 && m.cursor < len(m.nodes) {
			cursorRel = m.nodes[m.cursor].rel
		}
		m.st = msg.st
		m.rebuild(cursorRel)
		return m, nil

	case tea.KeyMsg:
		if m.loading || m.st == nil {
			return m, nil
		}
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.nodes)-1 {
				m.cursor++
			}
		case "g":
			m.cursor = 0
		case "G":
			m.cursor = len(m.nodes) - 1
		case "enter", "l", "right":
			if n, ok := m.node(); ok && n.isDir {
				m.expanded[n.rel] = true
			}
		case "h", "left", "backspace":
			if n, ok := m.node(); ok {
				if m.expanded[n.rel] {
					delete(m.expanded, n.rel)
				} else if parent := parentOf(n.rel); parent != "" {
					if i := m.indexOf(parent); i >= 0 {
						m.cursor = i
					}
				}
			}
		case "r":
			return m, m.analyzeCmd()
		case " ":
			return m, m.toggle()
		case "esc":
			return m, nav(m.back, nil)
		}
	}
	return m, nil
}

func (m *filesModel) node() (fileNode, bool) {
	if m.cursor >= 0 && m.cursor < len(m.nodes) {
		return m.nodes[m.cursor], true
	}
	return fileNode{}, false
}

func (m *filesModel) indexOf(rel string) int {
	for i, n := range m.nodes {
		if n.rel == rel {
			return i
		}
	}
	return -1
}

func (m *filesModel) toggle() tea.Cmd {
	n, ok := m.node()
	if !ok {
		return nil
	}
	editor := &ignore.Editor{Root: m.root}
	item := ignore.Item{Rel: n.rel, IsDir: n.isDir}
	var err error
	if n.included {
		err = editor.Exclude(m.st, []ignore.Item{item})
		m.notice = "Excluded " + n.rel + " (added to .gitignore)"
	} else {
		err = editor.Include(m.st, []ignore.Item{item})
		m.notice = "Included " + n.rel + " (tracked by git)"
	}
	if err != nil {
		m.notice = ""
		m.err = err.Error()
		return nil
	}
	m.err = ""
	return m.analyzeCmd()
}

// rebuild flattens the tree, restoring cursor by path.
func (m *filesModel) rebuild(cursorRel string) {
	children := map[string][]string{}
	for _, e := range m.st.Entries {
		parent := parentOf(e.Rel)
		children[parent] = append(children[parent], e.Rel)
	}
	dirSet := map[string]bool{}
	for _, e := range m.st.Entries {
		if e.IsDir {
			dirSet[e.Rel] = true
		}
	}

	if !m.built {
		m.built = true
		if len(m.st.Entries) <= 300 {
			for d := range dirSet {
				m.expanded[d] = true
			}
		} else {
			for _, e := range m.st.Entries {
				if e.IsDir && !strings.Contains(e.Rel, "/") {
					m.expanded[e.Rel] = true
				}
			}
		}
	}

	m.nodes = m.nodes[:0]
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, rel := range children[parent] {
			isDir := dirSet[rel]
			included := m.st.Included(rel)
			tracked := false
			if !isDir {
				tracked = m.st.Tracked[rel]
			}
			m.nodes = append(m.nodes, fileNode{
				rel: rel, isDir: isDir, depth: depth,
				included: included, tracked: tracked,
			})
			if isDir && m.expanded[rel] {
				walk(rel, depth+1)
			}
		}
	}
	walk("", 0)

	if cursorRel != "" {
		if i := m.indexOf(cursorRel); i >= 0 {
			m.cursor = i
		}
	}
	if m.cursor >= len(m.nodes) {
		m.cursor = len(m.nodes) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func parentOf(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return ""
}

func (m *filesModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	right := ""
	if m.st != nil {
		inc, exc := m.st.Counts()
		right = okStyle.Render("✓ "+itoa(inc)) + dimStyle.Render(" in repo · ") +
			dimStyle.Render(itoa(exc)+" excluded")
	} else {
		right = dimStyle.Render("scanning…")
	}
	lines := []string{a.header("Repository files", right), ""}

	if a.repoRoot == "" {
		lines = append(lines, "  No repository open.", "",
			"  "+keyStyle.Render("esc")+" back to home")
		return joinLines(lines, w)
	}
	lines = append(lines, dimStyle.Render("  "+m.root), "")

	if m.loading && m.st == nil {
		lines = append(lines, "  Scanning repository…")
	}

	listHeight := h - 6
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
	if end > len(m.nodes) {
		end = len(m.nodes)
	}
	for i := m.offset; i < end; i++ {
		n := m.nodes[i]
		indent := strings.Repeat("  ", n.depth+1)
		box := "[x] "
		style := checkedStyle
		if !n.included {
			box = "[ ] "
			style = uncheckedStyle
		}
		name := n.rel
		if j := strings.LastIndex(name, "/"); j >= 0 {
			name = name[j+1:]
		}
		if n.isDir {
			name += "/"
		}
		line := indent + style.Render(box) + name
		if i == m.cursor {
			line = indent + cursorGlyph.Render("❯ ") + style.Render(box) +
				lipgloss.NewStyle().Bold(true).Render(name)
		}
		lines = append(lines, line)
	}
	if len(m.nodes) == 0 && !m.loading {
		lines = append(lines, dimStyle.Render("  (empty repository)"))
	}

	if m.err != "" {
		lines = append(lines, "", errStyle.Render("  ✗ "+m.err))
	} else if m.notice != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.notice),
			dimStyle.Render("  run 'ngit update' (or press u in Status) to commit the change"))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("space include/exclude · enter/l expand · h collapse · r rescan · esc back · ? help"))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
