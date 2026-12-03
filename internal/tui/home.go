package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	git "github.com/nNightBMO/ngit/internal/git"
)

type homeModel struct {
	app    *App
	cursor int
	msg    string
}

func newHomeModel(a *App) *homeModel { return &homeModel{app: a} }

type homeItem struct {
	label  string
	desc   string
	action tea.Cmd
}

func (m *homeModel) items() []homeItem {
	a := m.app
	statusDesc := "no repository open"
	var statusAct tea.Cmd = func() tea.Msg {
		m.msg = "Open a repository first (choose \"Open repository\")."
		return nil
	}
	filesDesc := "edit .gitignore inclusion"
	filesAct := statusAct
	if a.repoRoot != "" {
		statusDesc = a.repoRoot
		statusAct = nav(screenStatus, nil)
		filesDesc = "choose what belongs to the repository"
		filesAct = nav(screenFiles, nil)
	}
	return []homeItem{
		{"Open repository", "choose any local directory", nav(screenDirs, dirRequest{
			label: "Choose a repository directory",
			start: a.startDir(),
			back:  screenHome,
			onSelect: func(path string) tea.Cmd {
				if isRepoAt(path) {
					root, _ := gitRootAt(path)
					a.repoRoot = root
					return nav(screenStatus, nil)
				}
				m.msg = "Not a git repository — use \"Create repository\" to set one up there."
				return nil
			},
		})},
		{"Create repository", "new GitHub repo with settings", nav(screenCreate, nil)},
		{"Account repositories", "browse, clone and manage your repos", nav(screenRepos, nil)},
		{"Repository status", statusDesc, statusAct},
		{"Select files", filesDesc, filesAct},
		{"Quit", "", func() tea.Msg { return tea.Quit() }},
	}
}

func (m *homeModel) onShow() tea.Cmd {
	m.msg = ""
	return nil
}

func (m *homeModel) inputFocused() bool { return false }

func (m *homeModel) helpText() string {
	return "up/down or j/k move · enter select · q quit"
}

func (m *homeModel) Init() tea.Cmd { return nil }

func (m *homeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		items := m.items()
		switch msg.String() {
		case "up", "k":
			m.cursor--
			if m.cursor < 0 {
				m.cursor = len(items) - 1
			}
		case "down", "j":
			m.cursor = (m.cursor + 1) % len(items)
		case "q":
			return m, func() tea.Msg { return tea.Quit() }
		case "enter":
			if m.cursor >= 0 && m.cursor < len(items) {
				return m, items[m.cursor].action
			}
		}
	case recentSelectedMsg:
		if isRepoAt(msg.path) {
			root, _ := gitRootAt(msg.path)
			m.app.repoRoot = root
			return m, nav(screenStatus, nil)
		}
		m.msg = "Not a git repository: " + msg.path
	}
	return m, nil
}

type recentSelectedMsg struct{ path string }

func (m *homeModel) View() string {
	a := m.app
	w := a.contentWidth()

	right := ""
	switch {
	case a.viewerLoaded && a.viewer != nil:
		right = "@" + a.viewer.Login
	case a.viewerLoaded && a.viewerErr != nil:
		right = errStyle.Render("gh not authenticated")
	default:
		right = dimStyle.Render("checking gh…")
	}

	items := m.items()
	lines := []string{
		a.header("Home", right),
		"",
	}
	if a.viewerLoaded && a.viewer != nil {
		name := a.viewer.Login
		if a.viewer.Name != "" {
			name = a.viewer.Name
		}
		lines = append(lines, headerStyle.Render("Hello, "+name+"!")+"  "+dimStyle.Render("Manage your GitHub repositories from the terminal."), "")
	}
	if a.repoRoot != "" {
		lines = append(lines, dimStyle.Render("Repository: ")+accentText.Render(a.repoRoot), "")
	}

	for i, it := range items {
		cursor := "  "
		label := it.label
		if i == m.cursor {
			cursor = cursorGlyph.Render("❯ ")
			label = selectedStyle.Render(label)
		}
		desc := ""
		if it.desc != "" {
			desc = dimStyle.Render("  " + it.desc)
		}
		lines = append(lines, cursor+label+desc)
	}

	if len(a.cfg.Recent) > 0 {
		lines = append(lines, "", sectionStyle.Render("Recent"))
		for _, r := range a.cfg.Recent {
			mark := dimStyle.Render("  · ")
			if r == a.repoRoot {
				mark = okStyle.Render("  ● ")
			}
			lines = append(lines, mark+r)
		}
	}

	if m.msg != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.msg))
	}

	body := joinLines(lines, w)
	return lipgloss.JoinVertical(lipgloss.Left,
		body,
		"",
		m.app.footer("↑↓/jk move · enter select · ? help · q quit"))
}

// startDir returns a sensible starting directory for pickers.
func (a *App) startDir() string {
	if a.repoRoot != "" {
		return a.repoRoot
	}
	if a.cfg.LastRepo != "" {
		if fi, err := os.Stat(a.cfg.LastRepo); err == nil && fi.IsDir() {
			return a.cfg.LastRepo
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "/"
}

func isRepoAt(path string) bool { return git.IsRepo(path) }

func gitRootAt(path string) (string, error) { return git.Root(path) }
