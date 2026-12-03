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

type detailLoadedMsg struct {
	detail  *gh.Detail
	starred bool
	err     error
}

type detailModel struct {
	app     *App
	summary gh.Repo
	d       *gh.Detail
	starred bool
	loading bool
	err     string
	cursor  int

	confirming bool
	nameInput  textinput.Model
	msg        string
}

func newDetailModel(a *App) *detailModel {
	ti := textinput.New()
	ti.CharLimit = 128
	return &detailModel{app: a, nameInput: ti}
}

func (m *detailModel) apply(data any) {
	if r, ok := data.(gh.Repo); ok {
		m.summary = r
		m.d = nil
		m.err = ""
		m.confirming = false
		m.msg = ""
		m.cursor = 0
	}
}

func (m *detailModel) onShow() tea.Cmd {
	if m.summary.Name == "" {
		return nil
	}
	if m.d == nil && !m.loading {
		m.loading = true
		owner, name := m.summary.Owner, m.summary.Name
		return func() tea.Msg {
			d, err := gh.View(owner, name)
			if err != nil {
				return detailLoadedMsg{err: err}
			}
			starred, _ := gh.IsStarred(owner, name)
			return detailLoadedMsg{detail: d, starred: starred}
		}
	}
	return nil
}

func (m *detailModel) inputFocused() bool { return m.confirming }

func (m *detailModel) helpText() string {
	if m.confirming {
		return "type the repository name to confirm deletion · esc cancel"
	}
	return "j/k choose action · enter run · esc back"
}

func (m *detailModel) Init() tea.Cmd { return nil }

func (m *detailModel) actions() []string {
	star := "Star repository"
	if m.starred {
		star = "Unstar repository"
	}
	return []string{
		"Clone…",
		"Browse files",
		"Edit settings",
		"Open in browser",
		star,
		"Delete…",
		"Back",
	}
}

func (m *detailModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case detailLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.d = msg.detail
		m.starred = msg.starred
		return m, nil

	case tea.KeyMsg:
		if m.confirming {
			switch msg.String() {
			case "esc":
				m.confirming = false
				m.nameInput.Blur()
				return m, nil
			case "enter":
				if m.nameInput.Value() == m.summary.Name {
					owner, name := m.summary.Owner, m.summary.Name
					m.confirming = false
					m.nameInput.Blur()
					return m, nav(screenLog, logJob{
						title: "Delete " + m.summary.FullName(),
						fn: func(emit func(string)) error {
							emit("Deleting github.com/" + owner + "/" + name + " …")
							return gh.Delete(owner, name)
						},
						origin: screenRepos,
						done: func(err error) {
							if err == nil {
								m.app.repos.repos = nil // force list refresh
							}
						},
					})
				}
				m.msg = "Name does not match."
				return m, nil
			}
			var cmd tea.Cmd
			m.nameInput, cmd = m.nameInput.Update(msg)
			return m, cmd
		}

		acts := m.actions()
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(acts)-1 {
				m.cursor++
			}
		case "enter":
			return m.runAction(m.cursor)
		case "esc":
			return m, nav(screenRepos, nil)
		}
	}
	return m, nil
}

func (m *detailModel) runAction(i int) (tea.Model, tea.Cmd) {
	r := m.summary
	owner, name := r.Owner, r.Name
	switch i {
	case 0: // clone
		return m, nav(screenDirs, dirRequest{
			label: "Clone " + r.FullName() + " to…",
			start: m.app.startDir(),
			back:  screenDetail,
			onSelect: func(dest string) tea.Cmd {
				return nav(screenLog, logJob{
					title:  "Clone " + r.FullName(),
					fn:     func(emit func(string)) error { return ops.Clone(dest, owner, name, emit) },
					origin: screenDetail,
				})
			},
		})
	case 1: // browse
		return m, nav(screenRemote, remoteRequest{owner: owner, name: name, back: screenDetail})
	case 2: // edit
		return m, nav(screenEdit, r)
	case 3: // open web
		return m, nav(screenLog, logJob{
			title: "Open in browser",
			fn: func(emit func(string)) error {
				url, _ := gh.OpenWeb(owner, name)
				emit("Opening " + url)
				return nil
			},
			origin: screenDetail,
		})
	case 4: // star toggle
		on := !m.starred
		verb := "Starring"
		if !on {
			verb = "Unstarring"
		}
		return m, nav(screenLog, logJob{
			title: verb + " " + r.FullName(),
			fn: func(emit func(string)) error {
				emit(verb + " " + r.FullName() + " …")
				return gh.SetStar(owner, name, on)
			},
			origin: screenDetail,
			done:   func(error) { m.d = nil }, // reload on return
		})
	case 5: // delete
		m.confirming = true
		m.msg = ""
		m.nameInput.SetValue("")
		m.nameInput.Placeholder = "type " + r.Name + " to confirm"
		m.nameInput.Focus()
		return m, textinput.Blink
	default:
		return m, nav(screenRepos, nil)
	}
}

func (m *detailModel) View() string {
	a := m.app
	w := a.contentWidth()

	title := "Repository"
	if m.summary.Name != "" {
		title = "Repository · " + m.summary.FullName()
	}
	right := ""
	if m.loading {
		right = dimStyle.Render("loading…")
	}
	lines := []string{a.header(title, right), ""}

	if m.err != "" {
		lines = append(lines, errStyle.Render("  ✗ "+m.err), "",
			dimStyle.Render("  r is not bound here — go back and press r to refresh."))
		return joinLines(lines, w)
	}

	if m.d != nil {
		d := m.d
		vis := strings.ToLower(d.Visibility)
		tags := tagStyle.Render(vis)
		if d.IsArchived {
			tags += tagStyle.Render("archived")
		}
		if d.IsFork {
			tags += tagStyle.Render("fork")
		}
		lines = append(lines, "  "+tags)
		if d.Description != "" {
			lines = append(lines, "")
			for _, l := range textutil.Wrap(d.Description, w-4) {
				lines = append(lines, "  "+l)
			}
		}
		lines = append(lines, "")
		meta := [][2]string{
			{"url", d.URL},
			{"branch", d.Branch},
			{"language", orDash(d.Language)},
			{"license", orDash(d.License)},
			{"stars", itoa(d.Stars) + "  forks " + itoa(d.Forks) + "  watchers " + itoa(d.Watchers)},
			{"issues", itoa(d.Issues) + " open · " + itoa(d.PullRequests) + " pull requests"},
			{"updated", textutil.RelTime(d.UpdatedAt) + " · pushed " + textutil.RelTime(d.PushedAt)},
		}
		for _, kv := range meta {
			lines = append(lines, dimStyle.Render("  "+textutil.PadRight(kv[0], 10))+kv[1])
		}
		if len(d.Topics) > 0 {
			lines = append(lines, dimStyle.Render("  topics      ")+strings.Join(d.Topics, ", "))
		}
		if d.IsEmpty {
			lines = append(lines, warnStyle.Render("  repository is empty"))
		}
	} else {
		lines = append(lines, "  Loading details…")
	}

	lines = append(lines, "", sectionStyle.Render("Actions"))
	for i, act := range m.actions() {
		if i == m.cursor {
			lines = append(lines, "  "+selectedStyle.Render(act))
		} else {
			lines = append(lines, "  "+act)
		}
	}

	if m.confirming {
		lines = append(lines, "",
			errStyle.Render("  This cannot be undone. Confirm deletion:"),
			"  "+m.nameInput.View())
	}
	if m.msg != "" {
		lines = append(lines, "", warnStyle.Render("  "+m.msg))
	}

	footer := "j/k actions · enter run · esc back · ? help"
	if m.confirming {
		footer = "type name + enter to delete · esc cancel"
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer(footer))
}
