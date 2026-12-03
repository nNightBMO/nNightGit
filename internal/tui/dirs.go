package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// dirRequest configures the directory picker.
type dirRequest struct {
	label    string
	start    string
	back     screenID
	onSelect func(path string) tea.Cmd
}

type dirRow struct {
	name  string
	isDir bool
	isUp  bool // ".."
	path  string
}

type dirsModel struct {
	app    *App
	req    dirRequest
	cwd    string
	rows   []dirRow
	cursor int
	offset int
	msg    string
	hidden bool

	input     textinput.Model
	inputMode bool
}

func newDirsModel(a *App) *dirsModel {
	ti := textinput.New()
	ti.Placeholder = "directory name"
	ti.CharLimit = 64
	return &dirsModel{app: a, input: ti}
}

func (m *dirsModel) apply(data any) {
	req, ok := data.(dirRequest)
	if !ok {
		req = dirRequest{label: "Choose directory", start: m.app.startDir(), back: screenHome}
	}
	m.req = req
	m.msg = ""
	m.inputMode = false
	m.input.SetValue("")
	start := req.start
	if start == "" {
		start = m.app.startDir()
	}
	m.loadDir(start)
}

func (m *dirsModel) loadDir(dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		m.msg = err.Error()
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || !fi.IsDir() {
		m.msg = "Not a directory: " + abs
		return
	}
	m.cwd = abs
	m.rows = nil
	if abs != string(filepath.Separator) {
		m.rows = append(m.rows, dirRow{name: "..", isDir: true, isUp: true,
			path: filepath.Dir(abs)})
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		m.msg = err.Error()
		return
	}
	var dirs, files []dirRow
	for _, e := range entries {
		name := e.Name()
		if !m.hidden && strings.HasPrefix(name, ".") {
			continue
		}
		row := dirRow{name: name, isDir: e.IsDir(), path: filepath.Join(abs, name)}
		if e.IsDir() {
			dirs = append(dirs, row)
		} else {
			files = append(files, row)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].name) < strings.ToLower(dirs[j].name) })
	sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].name) < strings.ToLower(files[j].name) })
	m.rows = append(m.rows, dirs...)
	m.rows = append(m.rows, files...)
	m.cursor = 0
	m.offset = 0
}

func (m *dirsModel) onShow() tea.Cmd {
	if m.cwd == "" {
		m.apply(nil)
	}
	return nil
}

func (m *dirsModel) inputFocused() bool { return m.inputMode }

func (m *dirsModel) helpText() string {
	if m.inputMode {
		return "enter create directory · esc cancel"
	}
	return "up/down move · enter select directory · l/right descend · h/left parent · " +
		"n new directory · . hidden files · ~ home · esc back"
}

func (m *dirsModel) Init() tea.Cmd { return nil }

func (m *dirsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.inputMode {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "esc":
				m.inputMode = false
				m.input.Blur()
				return m, nil
			case "enter":
				name := strings.TrimSpace(m.input.Value())
				if name != "" && name != "." && name != ".." && !strings.ContainsRune(name, filepath.Separator) {
					p := filepath.Join(m.cwd, name)
					if err := os.MkdirAll(p, 0o755); err != nil {
						m.msg = err.Error()
					} else {
						m.inputMode = false
						m.input.Blur()
						m.loadDir(p)
						return m, nil
					}
				} else if name != "" {
					m.msg = "Invalid directory name"
				}
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.rows)-1 {
				m.cursor++
			}
		case "g":
			m.cursor = 0
		case "G":
			m.cursor = len(m.rows) - 1
		case "h", "left", "backspace":
			if m.cwd != string(filepath.Separator) {
				m.loadDir(filepath.Dir(m.cwd))
			}
		case "l", "right":
			if r, ok := m.highlighted(); ok && r.isDir {
				m.loadDir(r.path)
			}
		case ".":
			m.hidden = !m.hidden
			cur := m.cwd
			m.loadDir(cur)
		case "~":
			if home, err := os.UserHomeDir(); err == nil {
				m.loadDir(home)
			}
		case "n":
			m.inputMode = true
			m.input.SetValue("")
			m.input.Focus()
			return m, textinput.Blink
		case "enter":
			r, ok := m.highlighted()
			if !ok {
				return m, nil
			}
			if r.isUp {
				m.loadDir(r.path)
				return m, nil
			}
			if !r.isDir {
				m.msg = "Not a directory: " + r.name
				return m, nil
			}
			return m, m.selectPath(r.path)
		case "esc":
			return m, nav(m.req.back, nil)
		}
	}
	return m, nil
}

func (m *dirsModel) highlighted() (dirRow, bool) {
	if m.cursor >= 0 && m.cursor < len(m.rows) {
		return m.rows[m.cursor], true
	}
	return dirRow{}, false
}

func (m *dirsModel) selectPath(path string) tea.Cmd {
	if m.req.onSelect != nil {
		return m.req.onSelect(path)
	}
	return nav(m.req.back, nil)
}

func (m *dirsModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	label := m.req.label
	if label == "" {
		label = "Choose directory"
	}
	lines := []string{a.header(label, dimStyle.Render(m.cwd)), ""}

	listHeight := h - 4
	if listHeight < 3 {
		listHeight = 3
	}
	// Scroll window around the cursor.
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+listHeight {
		m.offset = m.cursor - listHeight + 1
	}
	end := m.offset + listHeight
	if end > len(m.rows) {
		end = len(m.rows)
	}
	if len(m.rows) == 0 {
		lines = append(lines, dimStyle.Render("  (empty directory — press n to create one)"))
	}
	for i := m.offset; i < end; i++ {
		r := m.rows[i]
		glyph := "  "
		name := r.name
		if r.isDir {
			name += "/"
		}
		if i == m.cursor {
			glyph = cursorGlyph.Render("❯ ")
			name = selectedStyle.Render(name)
		} else if r.isUp {
			name = dimStyle.Render(name)
		} else if !r.isDir {
			name = dimStyle.Render(name)
		}
		lines = append(lines, glyph+name)
	}

	if m.msg != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.msg))
	}
	if m.inputMode {
		lines = append(lines, "", "  New directory: "+m.input.View())
	}

	footer := "enter select · l descend · h parent · n new · . hidden · esc back · ? help"
	if m.inputMode {
		footer = "enter create · esc cancel"
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer(footer))
}
