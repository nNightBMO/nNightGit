package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nNightBMO/ngit/internal/gh"
)

// edit field indices.
const (
	efDesc = iota
	efVis
	efHomepage
	efRename
	efArchive
	efIssues
	efWiki
	efProjects
	efSave
	efCount
)

var editVisNames = []string{"keep", "public", "private", "internal"}

type editModel struct {
	app     *App
	owner   string
	name    string
	cur     *gh.Detail
	loading bool
	err     string

	desc     textinput.Model
	homepage textinput.Model
	rename   textinput.Model
	visIdx   int
	archive  bool
	issues   bool
	wiki     bool
	projects bool
	filled   bool

	cursor int
	msg    string
}

func newEditModel(a *App) *editModel {
	mk := func(ph string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.CharLimit = 300
		return ti
	}
	return &editModel{
		app:      a,
		desc:     mk("repository description"),
		homepage: mk("https://…"),
		rename:   mk("new-name"),
	}
}

func (m *editModel) apply(data any) {
	if r, ok := data.(gh.Repo); ok {
		m.owner, m.name = r.Owner, r.Name
		m.cur = nil
		m.filled = false
		m.err = ""
		m.msg = ""
		m.cursor = efDesc
	}
}

func (m *editModel) onShow() tea.Cmd {
	if m.owner == "" {
		return nil
	}
	if m.cur == nil && !m.loading {
		m.loading = true
		owner, name := m.owner, m.name
		return func() tea.Msg {
			d, err := gh.View(owner, name)
			return editLoadedMsg{d: d, err: err}
		}
	}
	return nil
}

type editLoadedMsg struct {
	d   *gh.Detail
	err error
}

func (m *editModel) fill() {
	if m.filled || m.cur == nil {
		return
	}
	m.filled = true
	d := m.cur
	m.desc.SetValue(d.Description)
	m.homepage.SetValue(d.Homepage)
	m.rename.SetValue(m.name)
	m.archive = d.IsArchived
	m.issues = d.IssuesOn
	m.wiki = d.WikiOn
	m.projects = d.ProjectsOn
	m.visIdx = 0
	m.focusField()
}

func (m *editModel) isTextField(c int) bool {
	return c == efDesc || c == efHomepage || c == efRename
}

func (m *editModel) focusField() {
	m.desc.Blur()
	m.homepage.Blur()
	m.rename.Blur()
	switch m.cursor {
	case efDesc:
		m.desc.Focus()
	case efHomepage:
		m.homepage.Focus()
	case efRename:
		m.rename.Focus()
	}
}

func (m *editModel) moveCursor(delta int) tea.Cmd {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= efCount {
		m.cursor = efCount - 1
	}
	m.focusField()
	return textinput.Blink
}

func (m *editModel) inputFocused() bool {
	return m.desc.Focused() || m.homepage.Focused() || m.rename.Focused()
}

func (m *editModel) helpText() string {
	return "tab/up/down move · left/right change options · enter save · esc back"
}

func (m *editModel) Init() tea.Cmd { return nil }

func (m *editModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case editLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.cur = msg.d
		m.fill()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "down":
			return m, m.moveCursor(1)
		case "shift+tab", "up":
			return m, m.moveCursor(-1)
		case "left", "right":
			right := msg.String() == "right"
			switch m.cursor {
			case efVis:
				m.visIdx = cycle(m.visIdx, len(editVisNames), right)
				return m, nil
			case efArchive:
				m.archive = !m.archive
				return m, nil
			case efIssues:
				m.issues = !m.issues
				return m, nil
			case efWiki:
				m.wiki = !m.wiki
				return m, nil
			case efProjects:
				m.projects = !m.projects
				return m, nil
			}
		case "enter":
			if m.cursor == efSave || !m.isTextField(m.cursor) {
				return m.submit()
			}
		case "esc":
			return m, nav(screenDetail, gh.Repo{
				Owner: m.owner, Name: m.name,
			})
		}
		switch m.cursor {
		case efDesc:
			var cmd tea.Cmd
			m.desc, cmd = m.desc.Update(msg)
			return m, cmd
		case efHomepage:
			var cmd tea.Cmd
			m.homepage, cmd = m.homepage.Update(msg)
			return m, cmd
		case efRename:
			var cmd tea.Cmd
			m.rename, cmd = m.rename.Update(msg)
			return m, cmd
		}
	default:
		switch m.cursor {
		case efDesc:
			var cmd tea.Cmd
			m.desc, cmd = m.desc.Update(msg)
			return m, cmd
		case efHomepage:
			var cmd tea.Cmd
			m.homepage, cmd = m.homepage.Update(msg)
			return m, cmd
		case efRename:
			var cmd tea.Cmd
			m.rename, cmd = m.rename.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *editModel) submit() (tea.Model, tea.Cmd) {
	if m.cur == nil {
		return m, nil
	}
	var e gh.EditOpts
	changed := 0
	if desc := strings.TrimSpace(m.desc.Value()); desc != m.cur.Description {
		e.Description = &desc
		changed++
	}
	if m.visIdx > 0 {
		v := editVisNames[m.visIdx]
		e.Visibility = &v
		changed++
	}
	if hp := strings.TrimSpace(m.homepage.Value()); hp != m.cur.Homepage {
		e.Homepage = &hp
		changed++
	}
	if rn := strings.TrimSpace(m.rename.Value()); rn != "" && rn != m.name {
		e.Rename = &rn
		changed++
	}
	if m.archive != m.cur.IsArchived {
		v := m.archive
		e.Archive = &v
		changed++
	}
	if m.issues != m.cur.IssuesOn {
		v := m.issues
		e.EnableIssues = &v
		changed++
	}
	if m.wiki != m.cur.WikiOn {
		v := m.wiki
		e.EnableWiki = &v
		changed++
	}
	if m.projects != m.cur.ProjectsOn {
		v := m.projects
		e.EnableProjects = &v
		changed++
	}
	if changed == 0 {
		m.msg = "Nothing to change."
		return m, nil
	}
	m.msg = ""
	owner, name := m.owner, m.name
	detail := m.app.detail
	return m, nav(screenLog, logJob{
		title:  "Edit " + owner + "/" + name,
		fn:     func(emit func(string)) error { return gh.Edit(owner, name, e) },
		origin: screenDetail,
		done: func(err error) {
			if err == nil {
				detail.d = nil // reload details on return
			}
		},
	})
}

func (m *editModel) View() string {
	a := m.app
	w := a.contentWidth()

	right := ""
	if m.loading {
		right = dimStyle.Render("loading…")
	} else if m.cur != nil {
		right = dimStyle.Render(m.owner + "/" + m.name)
	}
	lines := []string{a.header("Edit repository", right), ""}

	if m.err != "" {
		lines = append(lines, errStyle.Render("  ✗ "+m.err))
		return joinLines(lines, w)
	}
	if m.cur == nil {
		lines = append(lines, "  Loading repository settings…")
		return joinLines(lines, w)
	}

	rows := [][2]string{
		{"Description", m.desc.View()},
		{"Visibility", formatChoices(editVisNames, m.visIdx, "keep")},
		{"Homepage", m.homepage.View()},
		{"Rename to", m.rename.View()},
		{"Archived", yesNo(m.archive)},
		{"Issues", yesNo(m.issues)},
		{"Wiki", yesNo(m.wiki)},
		{"Projects", yesNo(m.projects)},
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
	btn := "  Save changes"
	if m.cursor == efSave {
		btn = selectedStyle.Render("❯ Save changes")
	}
	lines = append(lines, btn)

	if m.msg != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.msg))
	}
	lines = append(lines, "", dimStyle.Render("  only changed fields are sent to GitHub"))

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("tab move · left/right change · enter save · esc back · ? help"))
}
