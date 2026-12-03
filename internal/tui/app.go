package tui

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nNightBMO/ngit/internal/config"
	"github.com/nNightBMO/ngit/internal/gh"
	git "github.com/nNightBMO/ngit/internal/git"
)

type screenID int

// TUI screens.
const (
	screenHome screenID = iota
	screenDirs
	screenCreate
	screenFiles
	screenStatus
	screenRepos
	screenDetail
	screenRemote
	screenEdit
	screenLog
)

func (s screenID) name() string {
	switch s {
	case screenHome:
		return "Home"
	case screenDirs:
		return "Choose directory"
	case screenCreate:
		return "Create repository"
	case screenFiles:
		return "Repository files"
	case screenStatus:
		return "Status"
	case screenRepos:
		return "Your repositories"
	case screenDetail:
		return "Repository"
	case screenRemote:
		return "Repository files (remote)"
	case screenEdit:
		return "Edit repository"
	case screenLog:
		return "Output"
	}
	return ""
}

// StartScreen selects the screen the TUI opens on.
type StartScreen int

// Available start screens.
const (
	StartHome StartScreen = iota
	StartFiles
)

// Options configure a TUI session.
type Options struct {
	Start  StartScreen
	Path   string // directory for StartFiles / initial repository
	Config *config.Config
}

// navigateMsg switches the active screen.
type navigateMsg struct {
	screen screenID
	data   any
}

// viewerMsg carries the authenticated GitHub user.
type viewerMsg struct {
	user *gh.User
	err  error
}

// screenModel is implemented by every screen.
type screenModel interface {
	tea.Model
	// onShow is called each time the screen becomes active.
	onShow() tea.Cmd
	// inputFocused reports whether a text input owns the keyboard.
	inputFocused() bool
	// helpText returns the per-screen key help.
	helpText() string
}

// App is the root Bubble Tea model routing between screens.
type App struct {
	opts   Options
	cfg    *config.Config
	width  int
	height int

	screen   screenID
	repoRoot string // currently opened local repository ("" = none)

	viewer       *gh.User
	viewerErr    error
	viewerLoaded bool

	helpOpen bool

	home   *homeModel
	dirs   *dirsModel
	create *createModel
	files  *filesModel
	status *statusModel
	repos  *reposModel
	detail *detailModel
	remote *remoteModel
	edit   *editModel
	logM   *logModel
}

// Run starts the TUI and blocks until it exits.
func Run(opts Options) error {
	cfg := opts.Config
	if cfg == nil {
		var err error
		cfg, err = config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "ngit: warning:", err)
			cfg = &config.Config{}
		}
	}
	a := &App{opts: opts, cfg: cfg, screen: screenHome}
	a.home = newHomeModel(a)
	a.dirs = newDirsModel(a)
	a.create = newCreateModel(a)
	a.files = newFilesModel(a)
	a.status = newStatusModel(a)
	a.repos = newReposModel(a)
	a.detail = newDetailModel(a)
	a.remote = newRemoteModel(a)
	a.edit = newEditModel(a)
	a.logM = newLogModel(a)

	// Resolve the starting location.
	startPath := opts.Path
	if startPath == "" {
		if cwd, err := os.Getwd(); err == nil {
			startPath = cwd
		}
	}
	if git.IsRepo(startPath) {
		if root, err := git.Root(startPath); err == nil {
			a.repoRoot = root
		}
	}
	if opts.Start == StartFiles && a.repoRoot != "" {
		a.screen = screenFiles
	}

	p := tea.NewProgram(a, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// allScreens returns every screen model (for broadcasting messages).
func (a *App) allScreens() []screenModel {
	return []screenModel{a.home, a.dirs, a.create, a.files, a.status,
		a.repos, a.detail, a.remote, a.edit, a.logM}
}

func (a *App) child() screenModel {
	switch a.screen {
	case screenHome:
		return a.home
	case screenDirs:
		return a.dirs
	case screenCreate:
		return a.create
	case screenFiles:
		return a.files
	case screenStatus:
		return a.status
	case screenRepos:
		return a.repos
	case screenDetail:
		return a.detail
	case screenRemote:
		return a.remote
	case screenEdit:
		return a.edit
	case screenLog:
		return a.logM
	}
	return a.home
}

func (a *App) saveCfg() {
	if err := a.cfg.Save(); err != nil {
		fmt.Fprintln(os.Stderr, "ngit: warning: save config:", err)
	}
}

// loadViewer loads the authenticated GitHub account in the background.
func loadViewerCmd() tea.Cmd {
	return func() tea.Msg {
		u, err := gh.Viewer()
		return viewerMsg{user: u, err: err}
	}
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	return tea.Batch(loadViewerCmd(), a.child().onShow())
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		// Broadcast to every screen: viewports sized before they are shown
		// would otherwise stay at zero dimensions.
		var cmds []tea.Cmd
		for _, s := range a.allScreens() {
			_, c := s.Update(msg)
			if c != nil {
				cmds = append(cmds, c)
			}
		}
		return a, tea.Batch(cmds...)

	case navigateMsg:
		a.screen = msg.screen
		var cmd tea.Cmd
		switch msg.screen {
		case screenDirs:
			a.dirs.apply(msg.data)
		case screenCreate:
			a.create.apply(msg.data)
		case screenLog:
			a.logM.apply(msg.data)
		case screenDetail:
			a.detail.apply(msg.data)
		case screenRemote:
			a.remote.apply(msg.data)
		case screenEdit:
			a.edit.apply(msg.data)
		case screenFiles:
			cmd = a.files.onShow()
		case screenStatus:
			cmd = a.status.onShow()
		case screenRepos:
			cmd = a.repos.onShow()
		case screenHome:
			cmd = a.home.onShow()
		}
		return a, tea.Batch(cmd, a.child().onShow())

	case viewerMsg:
		a.viewer, a.viewerErr, a.viewerLoaded = msg.user, msg.err, true
		_, cmd := a.child().Update(msg)
		return a, cmd

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			a.saveCfg()
			return a, tea.Quit
		}
		if a.helpOpen {
			if msg.String() == "?" || msg.String() == "esc" || msg.String() == "q" || msg.String() == "enter" {
				a.helpOpen = false
			}
			return a, nil
		}
		if msg.String() == "?" && !a.child().inputFocused() {
			a.helpOpen = true
			return a, nil
		}

	case tea.QuitMsg:
		a.saveCfg()
		return a, nil
	}

	_, cmd := a.child().Update(msg)
	return a, cmd
}

// View implements tea.Model.
func (a *App) View() string {
	if a.helpOpen {
		return a.helpView()
	}
	return a.child().View()
}

// helpView renders the global help overlay.
func (a *App) helpView() string {
	w := a.contentWidth()
	var b []string
	b = append(b, appTitleStyle.Render("nNightGit")+" "+dimStyle.Render("— help"))
	b = append(b, "")
	b = append(b, sectionStyle.Render("Global"))
	b = append(b, "  "+keyStyle.Render("ctrl+c")+"        quit")
	b = append(b, "  "+keyStyle.Render("?")+"            toggle this help")
	b = append(b, "  "+keyStyle.Render("esc")+"         go back")
	b = append(b, "")
	b = append(b, sectionStyle.Render(a.screen.name()))
	for _, line := range wrapHelp(a.child().helpText(), w-2) {
		b = append(b, "  "+line)
	}
	b = append(b, "")
	b = append(b, helpStyle.Render("press ? or esc to close"))
	return joinLines(b, w)
}

func wrapHelp(s string, w int) []string {
	var out []string
	cur := ""
	for _, r := range s {
		cur += string(r)
		if len(cur) >= w {
			out = append(out, cur)
			cur = ""
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}
