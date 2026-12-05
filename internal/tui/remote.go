package tui

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nNightBMO/ngit/internal/fsutil"
	"github.com/nNightBMO/ngit/internal/gh"
	"github.com/nNightBMO/ngit/internal/ops"
)

type remoteRequest struct {
	owner string
	name  string
	ref   string
	back  screenID
}

type remoteEntriesMsg struct {
	path    string
	entries []gh.Entry
	err     error
}

type remotePreviewMsg struct {
	path string
	data []byte
	err  error
}

type remoteModel struct {
	app   *App
	owner string
	name  string
	ref   string
	back  screenID

	path       string
	loadedPath string
	entries    []gh.Entry
	loading    bool
	err        string
	cursor     int
	offset     int

	previewing     bool
	previewPath    string
	previewLoading bool
	previewBinary  bool
	previewBytes   int
	preview        viewport.Model
	previewReady   bool
}

func newRemoteModel(a *App) *remoteModel {
	return &remoteModel{app: a, back: screenRepos}
}

func (m *remoteModel) apply(data any) {
	req, ok := data.(remoteRequest)
	if !ok {
		return
	}
	m.owner, m.name, m.ref, m.back = req.owner, req.name, req.ref, req.back
	m.path = ""
	m.loadedPath = ""
	m.entries = nil
	m.previewing = false
	m.cursor = 0
	m.offset = 0
	m.err = ""
}

func (m *remoteModel) onShow() tea.Cmd {
	if m.owner == "" {
		return nil
	}
	if m.entries == nil || m.loadedPath != m.path {
		return m.loadEntriesCmd()
	}
	return nil
}

func (m *remoteModel) loadEntriesCmd() tea.Cmd {
	m.loading = true
	m.err = ""
	owner, name, ref, path := m.owner, m.name, m.ref, m.path
	return func() tea.Msg {
		entries, err := gh.ListContents(owner, name, path, ref)
		return remoteEntriesMsg{path: path, entries: entries, err: err}
	}
}

func (m *remoteModel) inputFocused() bool { return false }

func (m *remoteModel) helpText() string {
	if m.previewing {
		return "up/down/pgup/pgdn scroll · esc close preview · d download this file"
	}
	return "j/k move · enter open dir or preview file · h/backspace parent dir · " +
		"d download · esc back"
}

func (m *remoteModel) Init() tea.Cmd { return nil }

func (m *remoteModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case remoteEntriesMsg:
		if msg.path != m.path {
			return m, nil
		}
		m.loading = false
		m.loadedPath = m.path
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.err = ""
		m.entries = msg.entries
		m.cursor, m.offset = 0, 0
		return m, nil

	case remotePreviewMsg:
		if msg.path != m.previewPath {
			return m, nil
		}
		m.previewLoading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.previewBinary = false
		m.previewBytes = len(msg.data)
		for _, b := range msg.data {
			if b == 0 {
				m.previewBinary = true
				break
			}
		}
		if !m.previewBinary {
			content := string(msg.data)
			lines := strings.Split(content, "\n")
			// Strip CR so Windows-line-ending files preview cleanly.
			for i, l := range lines {
				lines[i] = strings.TrimSuffix(l, "\r")
			}
			if len(lines) > 5000 {
				lines = lines[:5000]
				lines = append(lines, "… (truncated)")
			}
			m.preview.SetContent(strings.Join(lines, "\n"))
			m.previewReady = true
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.preview.Width = msg.Width - 4
		m.preview.Height = msg.Height - 8
		return m, nil

	case tea.KeyMsg:
		if m.previewing {
			switch msg.String() {
			case "esc", "q":
				m.previewing = false
				return m, nil
			case "d":
				if e, ok := m.entry(); ok && e.Type == "file" {
					m.previewing = false
					return m, m.downloadFlow(e)
				}
				return m, nil
			}
			var cmd tea.Cmd
			m.preview, cmd = m.preview.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.entries)-1 {
				m.cursor++
			}
		case "g":
			m.cursor = 0
		case "G":
			m.cursor = len(m.entries) - 1
		case "h", "left", "backspace":
			if m.path == "" {
				return m, nav(m.back, nil)
			}
			m.path = parentOf(m.path)
			return m, m.loadEntriesCmd()
		case "enter":
			e, ok := m.entry()
			if !ok {
				return m, nil
			}
			switch e.Type {
			case "dir":
				m.path = e.Path
				return m, m.loadEntriesCmd()
			default:
				m.previewing = true
				m.previewLoading = true
				m.previewPath = e.Path
				m.previewBinary = false
				m.previewReady = false
				m.err = ""
				owner, name, ref, p := m.owner, m.name, m.ref, e.Path
				return m, func() tea.Msg {
					data, err := gh.RawContent(owner, name, p, ref)
					return remotePreviewMsg{path: p, data: data, err: err}
				}
			}
		case "d":
			if e, ok := m.entry(); ok {
				return m, m.downloadFlow(e)
			}
		case "r":
			m.loadedPath = ""
			return m, m.loadEntriesCmd()
		case "esc":
			return m, nav(m.back, nil)
		}
	}
	return m, nil
}

func (m *remoteModel) entry() (gh.Entry, bool) {
	if m.cursor >= 0 && m.cursor < len(m.entries) {
		return m.entries[m.cursor], true
	}
	return gh.Entry{}, false
}

func (m *remoteModel) downloadFlow(e gh.Entry) tea.Cmd {
	owner, name, ref := m.owner, m.name, m.ref
	return nav(screenDirs, dirRequest{
		label: "Download " + e.Name + " to…",
		start: m.app.startDir(),
		back:  screenRemote,
		onSelect: func(dest string) tea.Cmd {
			if e.Type == "file" {
				destFile := filepath.Join(dest, e.Name)
				return nav(screenLog, logJob{
					title: "Download " + e.Path,
					fn: func(emit func(string)) error {
						return ops.DownloadFile(owner, name, e.Path, ref, destFile, emit)
					},
					origin: screenRemote,
				})
			}
			return nav(screenLog, logJob{
				title: "Download " + e.Path + "/",
				fn: func(emit func(string)) error {
					return ops.DownloadDir(owner, name, e.Path, ref, dest, emit)
				},
				origin: screenRemote,
			})
		},
	})
}

func (m *remoteModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	crumb := m.owner + "/" + m.name
	if m.path != "" {
		crumb += " / " + m.path
	}
	right := dimStyle.Render(crumb)
	if m.loading {
		right = dimStyle.Render("loading…")
	}
	lines := []string{a.header("Repository files (remote)", right), ""}

	if m.previewing {
		body := ""
		if m.previewLoading {
			body = "  Loading " + m.previewPath + " …"
		} else if m.previewBinary {
			body = "  Binary file: " + m.previewPath + " (" + fsutil.HumanSize(int64(m.previewBytes)) + ")\n" +
				"  No preview available — press d to download it."
		} else if m.previewReady {
			pv := m.preview
			pv.SetXOffset(0)
			body = "  " + m.previewPath + "\n" +
				lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(accentDim).
					Render(m.preview.View())
		}
		footer := "up/down scroll · esc close · d download · ? help"
		return lipgloss.JoinVertical(lipgloss.Left,
			joinLines([]string{lines[0], "", body}, w),
			strings.Repeat("\n", max(0, a.height-strings.Count(body, "\n")-4)),
			m.app.footer(footer))
	}

	if m.err != "" {
		lines = append(lines, errStyle.Render("  ✗ "+m.err), "",
			dimStyle.Render("  esc back · r retry"))
		return joinLines(lines, w)
	}
	if m.loading && m.entries == nil {
		lines = append(lines, "  Loading…")
		return joinLines(lines, w)
	}
	if m.path != "" {
		lines = append(lines, dimStyle.Render("  ../"), "")
	}

	listHeight := h - 5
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
	if end > len(m.entries) {
		end = len(m.entries)
	}
	for i := m.offset; i < end; i++ {
		e := m.entries[i]
		name := e.Name
		if e.Type == "dir" {
			name += "/"
		}
		meta := ""
		if e.Type == "file" {
			meta = dimStyle.Render("  " + fsutil.HumanSize(e.Size))
		}
		row := "  " + name + meta
		if i == m.cursor {
			row = "  " + selectedStyle.Render(name) + meta
		}
		lines = append(lines, row)
	}
	if len(m.entries) == 0 && !m.loading {
		lines = append(lines, dimStyle.Render("  (empty directory)"))
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		m.app.footer("j/k move · enter open · h parent · d download · r refresh · esc back · ? help"))
}
