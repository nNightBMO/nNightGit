package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// logJob describes a long-running operation shown on the output screen.
type logJob struct {
	title  string
	fn     func(emit func(string)) error
	origin screenID // screen to return to when the job finishes
	done   func(err error)
}

type opLineMsg struct{ line string }
type opClosedMsg struct{}
type opDoneMsg struct{ err error }

const maxLogLines = 2000

// logModel streams operation output.
type logModel struct {
	app    *App
	job    *logJob
	title  string
	lines  []string
	done   bool
	err    error
	runErr error

	linesCh chan string
	doneCh  chan error
	running bool

	spin spinner.Model
}

func newLogModel(a *App) *logModel {
	return &logModel{app: a, spin: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

// apply receives the logJob payload from navigateMsg.
func (m *logModel) apply(data any) {
	job, ok := data.(logJob)
	if !ok {
		return
	}
	m.job = &job
	m.title = job.title
	m.lines = nil
	m.done = false
	m.err = nil
	m.linesCh = make(chan string, 256)
	m.doneCh = make(chan error, 1)
	m.running = true
	ch, dch := m.linesCh, m.doneCh
	go func() {
		err := job.fn(func(s string) { ch <- s })
		close(ch)
		dch <- err
	}()
}

func (m *logModel) onShow() tea.Cmd {
	if !m.running {
		return nil
	}
	return tea.Batch(m.readCmd(), m.spin.Tick)
}

func (m *logModel) readCmd() tea.Cmd {
	ch := m.linesCh
	return func() tea.Msg {
		line, ok := <-ch
		if !ok {
			return opClosedMsg{}
		}
		return opLineMsg{line: line}
	}
}

func (m *logModel) waitCmd() tea.Cmd {
	dch := m.doneCh
	return func() tea.Msg {
		return opDoneMsg{err: <-dch}
	}
}

func (m *logModel) Init() tea.Cmd { return nil }

func (m *logModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case opLineMsg:
		m.lines = append(m.lines, msg.line)
		if len(m.lines) > maxLogLines {
			m.lines = m.lines[len(m.lines)-maxLogLines:]
		}
		if m.running {
			return m, m.readCmd()
		}
		return m, nil

	case opClosedMsg:
		if m.running {
			return m, m.waitCmd()
		}
		return m, nil

	case opDoneMsg:
		m.running = false
		m.done = true
		m.err = msg.err
		if m.job != nil && m.job.done != nil {
			m.job.done(msg.err)
		}
		return m, nil

	case spinner.TickMsg:
		if !m.running {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case tea.KeyMsg:
		if m.running {
			return m, nil // only ctrl+c (handled globally) while running
		}
		switch msg.String() {
		case "enter", "esc", "q", "backspace":
			origin := screenHome
			if m.job != nil {
				origin = m.job.origin
			}
			return m, nav(origin, nil)
		}
	}
	return m, nil
}

func (m *logModel) inputFocused() bool { return false }

func (m *logModel) helpText() string {
	if m.running {
		return "ctrl+c quit while the operation is running"
	}
	return "enter/esc/q go back to the previous screen"
}

// View implements tea.Model.
func (m *logModel) View() string {
	a := m.app
	w := a.contentWidth()
	h := a.bodyHeight()

	right := ""
	if m.running {
		right = m.spin.View() + " working…"
	} else if m.err != nil {
		right = errStyle.Render("✗ failed")
	} else {
		right = okStyle.Render("✓ done")
	}
	lines := []string{a.header(m.title, right), ""}

	visible := h - 3
	if visible < 3 {
		visible = 3
	}
	body := m.lines
	if len(body) > visible {
		body = body[len(body)-visible:]
	}
	for _, l := range body {
		lines = append(lines, clipANSI(l, w))
	}
	if m.err != nil {
		lines = append(lines, "", errStyle.Render("✗ "+m.err.Error()))
	} else if m.done && m.job != nil {
		lines = append(lines, "", okStyle.Render("✓ "+m.title+" — finished"))
	}

	var footer string
	if m.running {
		footer = helpStyle.Render("running… press ctrl+c to quit")
	} else {
		footer = helpStyle.Render("enter/esc back · ? help")
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		joinLines(lines, w),
		strings.Repeat("\n", max(0, a.height-len(lines)-1)),
		footer)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
