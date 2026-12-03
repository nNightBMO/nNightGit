package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nNightBMO/ngit/internal/gh"
	"github.com/nNightBMO/ngit/internal/ops"
	"github.com/nNightBMO/ngit/internal/textutil"
)

type reposLoadedMsg struct {
	repos []gh.Repo
	err   error
}

type reposModel struct {
	app       *App
	repos     []gh.Repo
	filtered  []gh.Repo
	loading   bool
	err       string
	cursor    int
	offset    int
	query     string
	filtering bool
	filter    textinput.Model
	built     bool
}

func newReposModel(a *App) *reposModel {
	ti := textinput.New()
	ti.Placeholder = "filter repositories"
	ti.CharLimit = 64
	return &reposModel{app: a, filter: ti}
}

func (m *reposModel) onShow() tea.Cmd {
	if m.repos == nil && !m.loading {
		return m.loadCmd()
	}
	return nil
}

func (m *reposModel) loadCmd() tea.Cmd {
	m.loading = true
	m.err = ""
	return func() tea.Msg {
		repos, err := gh.ListRepos(100)
		return reposLoadedMsg{repos: repos, err: err}
	}
}

func (m *reposModel) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(m.query))
	m.filtered = m.filtered[:0]
	for _, r := range m.repos {
		if q == "" ||
			strings.Contains(strings.ToLower(r.Name), q) ||
			strings.Contains(strings.ToLower(r.Description), q) ||
			strings.Contains(strings.ToLower(r.FullName()), q) {
			m.filtered = append(m.filtered, r)
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *reposModel) inputFocused() bool { return m.filtering }

func (m *reposModel) helpText() string {
	return "j/k move · enter repository details · / filter · c clone · b browse files · " +
		"o open in browser · r refresh · esc back"
}

func (m *reposModel) Init() tea.Cmd { return nil }

func (m *reposModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case reposLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.repos = msg.repos
		m.applyFilter()
		return m, nil

	case tea.KeyMsg:
		if m.filtering {
			switch msg.String() {
			case "esc":
				m.filtering = false
				m.filter.Blur()
				return m, nil
			case "enter":
				m.filtering = false
				m.filter.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			m.query = m.filter.Value()
			m.applyFilter()
			return m, cmd
		}

		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
		case "g":
			m.cursor = 0
		case "G":
			m.cursor = len(m.filtered) - 1
		case "/":
			m.filtering = true
			m.filter.Focus()
			return m, textinput.Blink
		case "r":
			m.repos = nil
			return m, m.loadCmd()
		case "esc":
			return m, nav(screenHome, nil)
		case "enter":
			if r, ok := m.repo(); ok {
				return m, nav(screenDetail, r)
			}
		case "b":
			if r, ok := m.repo(); ok {
				return m, nav(screenRemote, remoteRequest{
					owner: r.Owner, name: r.Name, back: screenRepos,
				})
			}
		case "c":
			if r, ok := m.repo(); ok {
				return m, m.cloneFlow(r)
			}
		case "o":
			if r, ok := m.repo(); ok {
				owner, name := r.Owner, r.Name
				return m, nav(screenLog, logJob{
					title: "Open in browser",
					fn: func(emit func(string)) error {
						url, _ := gh.OpenWeb(owner, name)
						emit("Opening " + url)
						return nil
					},
					origin: screenRepos,
				})
			}
		}
	}
	return m, nil
}

func (m *reposModel) repo() (gh.Repo, bool) {
	if m.cursor >= 0 && m.cursor < len(m.filtered) {
		return m.filtered[m.cursor], true
	}
	return gh.Repo{}, false
}

func (m *reposModel) cloneFlow(r gh.Repo) tea.Cmd {
	owner, name := r.Owner, r.Name
	return nav(screenDirs, dirRequest{
		label: "Clone " + r.FullName() + " to…",
		start: m.app.startDir(),
		back:  screenRepos,
		onSelect: func(dest string) tea.Cmd {
			return nav(screenLog, logJob{
				title:  "Clone " + r.FullName(),
				fn:     func(emit func(string)) error { return ops.Clone(dest, owner, name, emit) },
				origin: screenRepos,
			})
		},
	})
}

func (m *reposModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	right := ""
	switch {
	case m.loading && m.repos == nil:
		right = dimStyle.Render("loading…")
	case m.err != "":
		right = errStyle.Render("error")
	default:
		right = dimStyle.Render(itoa(len(m.filtered)) + " repos")
	}
	title := "Your repositories"
	if a.viewer != nil {
		title = "Repositories of @" + a.viewer.Login
	}
	lines := []string{a.header(title, right), ""}

	if m.filtering || m.query != "" {
		q := m.query
		if m.filtering {
			q = m.filter.View()
		} else {
			q = dimStyle.Render("filter: " + m.query)
		}
		lines = append(lines, "  "+q, "")
	}

	if m.err != "" {
		lines = append(lines, errStyle.Render("  ✗ "+m.err), "",
			dimStyle.Render("  Is gh authenticated? Run 'ngit auth login'."), "",
			"  "+keyStyle.Render("r")+" retry · "+keyStyle.Render("esc")+" back")
		return joinLines(lines, w)
	}
	if m.loading && m.repos == nil {
		lines = append(lines, "  Loading repositories…")
		return joinLines(lines, w)
	}
	if len(m.filtered) == 0 {
		lines = append(lines, dimStyle.Render("  No repositories match."))
		return joinLines(lines, w)
	}

	listHeight := h - 4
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
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	twoPane := w >= 100
	listW := w
	if twoPane {
		listW = w * 60 / 100
	}

	var listLines []string
	for i := m.offset; i < end; i++ {
		r := m.filtered[i]
		vis := "private"
		if !r.IsPrivate {
			vis = "public"
		}
		if r.IsArchived {
			vis = "archived"
		}
		meta := dimStyle.Render(textutil.Truncate(vis, 8) + "  " +
			textutil.Truncate(orDash(r.Language), 10) + "  " +
			textutil.Truncate(textutil.RelTime(r.PushedAt), 9))
		row := "  " + textutil.PadRight(r.Name, 24) + meta
		if i == m.cursor {
			row = "  " + selectedStyle.Render(textutil.Truncate(r.Name, 24)) + " " + meta
		}
		listLines = append(listLines, row)
	}

	if !twoPane {
		lines = append(lines, listLines...)
	} else {
		// Left list, right preview of the highlighted repository.
		left := listLines
		rightPane := m.previewPane(listW - (w * 60 / 100) - 1)
		// Pad left column to equal height.
		for len(left) < len(rightPane) {
			left = append(left, "")
		}
		for len(rightPane) < len(left) {
			rightPane = append(rightPane, "")
		}
		joined := make([]string, 0, len(left))
		lw := w * 60 / 100
		for i := range left {
			joined = append(joined, clipANSI(left[i], lw)+strings.Repeat(" ", max(0, lw-countGlyphs(left[i])))+
				"│ "+rightPane[i])
		}
		lines = append(lines, joined...)
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("j/k move · enter details · / filter · c clone · b browse · o open · r refresh · esc back · ? help"))
}

func (m *reposModel) previewPane(width int) []string {
	if width < 20 {
		return []string{""}
	}
	r, ok := m.repo()
	if !ok {
		return []string{dimStyle.Render("  (nothing selected)")}
	}
	out := []string{accentText.Render(r.FullName())}
	if r.Description != "" {
		for _, l := range textutil.Wrap(r.Description, width-3) {
			out = append(out, dimStyle.Render("  "+l))
		}
	}
	out = append(out, "")
	out = append(out, dimStyle.Render("  visibility  ")+r.Visibility)
	if r.Language != "" {
		out = append(out, dimStyle.Render("  language    ")+r.Language)
	}
	if r.Branch != "" {
		out = append(out, dimStyle.Render("  branch      ")+r.Branch)
	}
	out = append(out, dimStyle.Render("  stars       ")+itoa(r.Stars)+
		dimStyle.Render("   forks ")+itoa(r.Forks))
	out = append(out, dimStyle.Render("  pushed      ")+textutil.RelTime(r.PushedAt))
	out = append(out, dimStyle.Render("  updated     ")+textutil.RelTime(r.UpdatedAt))
	out = append(out, "")
	out = append(out, dimStyle.Render("  "+r.URL))
	if r.IsArchived {
		out = append(out, warnStyle.Render("  ⚠ archived"))
	}
	return out
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
