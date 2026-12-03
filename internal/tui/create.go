package tui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nNightBMO/ngit/internal/ops"
)

var (
	gitignoreTemplates = []string{"", "Go", "Python", "JavaScript", "Rust", "Java",
		"C", "C++", "C#", "Ruby", "PHP", "Swift", "Kotlin", "Dart", "Shell"}
	licenseKeys = []string{"", "MIT", "Apache-2.0", "GPL-3.0", "BSD-3-Clause",
		"ISC", "MPL-2.0", "AGPL-3.0", "Unlicense"}
	visibilityNames = []string{"private", "public", "internal"}
)

// create field indices.
const (
	cfName = iota
	cfPath
	cfDesc
	cfVis
	cfGitignore
	cfLicense
	cfReadme
	cfPush
	cfSubmit
	cfCount
)

type createPrefill struct{ path string }

type createModel struct {
	app *App

	name, path, desc textinput.Model
	cursor           int

	visIdx, giIdx, licIdx int
	readme, push          bool

	msg    string
	inited bool
}

func newCreateModel(a *App) *createModel {
	mk := func(ph string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.CharLimit = 200
		return ti
	}
	return &createModel{
		app:  a,
		name: mk("my-project"),
		path: mk("./directory"),
		desc: mk("What is this project?"),
	}
}

func (m *createModel) ensureDefaults() {
	if m.inited {
		return
	}
	m.inited = true
	d := m.app.cfg.Defaults
	switch d.Visibility {
	case "public":
		m.visIdx = 1
	case "internal":
		m.visIdx = 2
	default:
		m.visIdx = 0
	}
	for i, t := range gitignoreTemplates {
		if t == d.Gitignore {
			m.giIdx = i
		}
	}
	for i, l := range licenseKeys {
		if l == d.License {
			m.licIdx = i
		}
	}
	m.readme = d.ReadmeOn()
	m.push = d.PushOn()
	m.path.SetValue(m.app.startDir())
	m.focusField()
}

func (m *createModel) apply(data any) {
	if pf, ok := data.(createPrefill); ok && pf.path != "" {
		oldBase := filepath.Base(strings.TrimSpace(m.path.Value()))
		m.path.SetValue(pf.path)
		cur := strings.TrimSpace(m.name.Value())
		if cur == "" || cur == oldBase {
			m.name.SetValue(filepath.Base(pf.path))
		}
	}
}

func (m *createModel) onShow() tea.Cmd {
	m.ensureDefaults()
	m.focusField()
	return textinput.Blink
}

func (m *createModel) isTextField(c int) bool {
	return c == cfName || c == cfPath || c == cfDesc
}

func (m *createModel) focusField() {
	m.name.Blur()
	m.path.Blur()
	m.desc.Blur()
	switch m.cursor {
	case cfName:
		m.name.Focus()
	case cfPath:
		m.path.Focus()
	case cfDesc:
		m.desc.Focus()
	}
}

func (m *createModel) moveCursor(delta int) tea.Cmd {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= cfCount {
		m.cursor = cfCount - 1
	}
	m.focusField()
	return textinput.Blink
}

func (m *createModel) inputFocused() bool {
	return m.name.Focused() || m.path.Focused() || m.desc.Focused()
}

func (m *createModel) helpText() string {
	return "tab/shift+tab or up/down move fields · left/right change options · " +
		"enter create repository · esc back"
}

func (m *createModel) Init() tea.Cmd { return nil }

func (m *createModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "down":
			return m, m.moveCursor(1)
		case "shift+tab", "up":
			return m, m.moveCursor(-1)
		case "left", "right":
			right := msg.String() == "right"
			switch m.cursor {
			case cfVis:
				m.visIdx = cycle(m.visIdx, len(visibilityNames), right)
				return m, nil
			case cfGitignore:
				m.giIdx = cycle(m.giIdx, len(gitignoreTemplates), right)
				return m, nil
			case cfLicense:
				m.licIdx = cycle(m.licIdx, len(licenseKeys), right)
				return m, nil
			case cfReadme:
				m.readme = !m.readme
				return m, nil
			case cfPush:
				m.push = !m.push
				return m, nil
			}
		case "enter":
			return m, m.submit()
		case "esc":
			return m, nav(screenHome, nil)
		}
		// Forward typing to the focused text field.
		switch m.cursor {
		case cfName:
			var cmd tea.Cmd
			m.name, cmd = m.name.Update(msg)
			return m, cmd
		case cfPath:
			var cmd tea.Cmd
			m.path, cmd = m.path.Update(msg)
			return m, cmd
		case cfDesc:
			var cmd tea.Cmd
			m.desc, cmd = m.desc.Update(msg)
			return m, cmd
		}
	default:
		switch m.cursor {
		case cfName:
			var cmd tea.Cmd
			m.name, cmd = m.name.Update(msg)
			return m, cmd
		case cfPath:
			var cmd tea.Cmd
			m.path, cmd = m.path.Update(msg)
			return m, cmd
		case cfDesc:
			var cmd tea.Cmd
			m.desc, cmd = m.desc.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func cycle(i, n int, forward bool) int {
	if forward {
		return (i + 1) % n
	}
	return (i - 1 + n) % n
}

func (m *createModel) submit() tea.Cmd {
	a := m.app
	dir := strings.TrimSpace(m.path.Value())
	if dir == "" {
		dir, _ = os.Getwd()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		m.msg = err.Error()
		return nil
	}
	name := strings.TrimSpace(m.name.Value())
	if name == "" {
		name = filepath.Base(abs)
	}
	opts := ops.CreateOptions{
		Dir:         abs,
		Name:        name,
		Visibility:  visibilityNames[m.visIdx],
		Description: strings.TrimSpace(m.desc.Value()),
		License:     licenseKeys[m.licIdx],
		Gitignore:   gitignoreTemplates[m.giIdx],
		Readme:      m.readme,
		Push:        m.push,
	}
	if err := opts.Validate(); err != nil {
		m.msg = err.Error()
		return nil
	}
	m.msg = ""
	done := func(err error) {
		if err == nil {
			a.repoRoot = abs
			a.cfg.TouchRecent(abs)
			a.saveCfg()
		}
	}
	return nav(screenLog, logJob{
		title:  "Create repository",
		fn:     func(emit func(string)) error { return ops.Create(opts, emit) },
		origin: screenHome,
		done:   done,
	})
}

func (m *createModel) View() string {
	a := m.app
	w := a.contentWidth()

	lines := []string{a.header("Create repository", ""), ""}

	rows := [][2]string{
		{"Name", m.name.View()},
		{"Path", m.path.View()},
		{"Description", m.desc.View()},
		{"Visibility", formatChoices(visibilityNames, m.visIdx, "private")},
		{".gitignore", formatChoices(gitignoreTemplates, m.giIdx, "none")},
		{"License", formatChoices(licenseKeys, m.licIdx, "none")},
		{"README", yesNo(m.readme)},
		{"Push after", yesNo(m.push)},
	}
	for i, row := range rows {
		marker := "  "
		label := labelStyle.Render(row[0])
		value := row[1]
		if i == m.cursor {
			marker = cursorGlyph.Render("❯ ")
			label = labelStyle.Bold(true).Foreground(fg).Render(row[0])
			if !m.isTextField(i) {
				value = accentText.Render(value)
			}
		}
		lines = append(lines, marker+label+value)
	}

	lines = append(lines, "")
	btn := "  Create repository"
	if m.cursor == cfSubmit {
		btn = selectedStyle.Render("❯ Create repository")
	}
	lines = append(lines, btn)

	if m.msg != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.msg))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("tab move · left/right change · enter create · esc back · ? help"))
}

func formatChoices(list []string, idx int, emptyLabel string) string {
	// Show prev › current ‹ next for a compact cycle widget.
	val := list[idx]
	if val == "" {
		val = emptyLabel
	}
	prev := ""
	if idx > 0 {
		prev = list[idx-1]
		if prev == "" {
			prev = emptyLabel
		}
	}
	next := ""
	if idx < len(list)-1 {
		next = list[idx+1]
		if next == "" {
			next = emptyLabel
		}
	}
	out := ""
	if prev != "" {
		out += dimStyle.Render(prev + " › ")
	}
	out += val
	if next != "" {
		out += dimStyle.Render(" ‹ " + next)
	}
	return out
}

func yesNo(v bool) string {
	if v {
		return okStyle.Render("yes")
	}
	return dimStyle.Render("no")
}
