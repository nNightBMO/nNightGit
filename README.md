# nNightGit

**nNightGit** (`ngit`) is a single-binary CLI + TUI for managing GitHub repositories
from the terminal. It wraps `git` and `gh` so you can create repositories, choose
exactly which files belong to them, push updates, and browse/clone/edit every repo
on your account — without leaving the terminal.

```
ngit            # open the TUI
ngit update     # stage, commit and push everything that belongs to the repo
```

## Features

- **TUI and CLI in one binary** — run `ngit` for the interface, `ngit <command>` for scripts.
- **`ngit update`** — stages everything per `.gitignore`, commits with a timestamped
  message and pushes. Nothing to commit or push? The step is skipped quietly.
- **Create repositories** with settings: name, path, description, visibility
  (private/public/internal), `.gitignore` template, license, README, push-after-create.
- **Pick exactly which files go into the repo** — an interactive tree where each
  file/folder is included or excluded by writing anchored patterns and `!`
  negations into `.gitignore` and updating the git index immediately.
- **Browse all repositories on your account** — filter, view details (README-style
  metadata, topics, stats), clone, download, edit settings (description, visibility,
  rename, homepage, archive, issues/wiki/projects), star, open in the browser, or
  delete with typed confirmation.
- **Remote file browser** — walk any repository's files on GitHub, preview text
  files inline, and download a single file or a whole directory.
- **Auto git identity** — if git has no `user.name`/`user.email`, one is derived
  from your GitHub account (`ID+login@users.noreply.github.com`) and set
  repository-locally.

## Requirements

- Go ≥ 1.27 to build; at runtime only:
  - [`git`](https://git-scm.com)
  - [`gh`](https://cli.github.com) — authenticated (`gh auth login`)

Supported platforms: **Linux**, **macOS** and **Windows** (amd64 and arm64 each). The
TUI enables UTF-8 on the Windows console automatically, so non-ASCII paths work.

## Install

```sh
git clone https://github.com/nNightBMO/nNightGit.git
cd nNightGit
make build          # → bin/ngit
make install        # → $GOPATH/bin/ngit
```

Without `make` (any platform, including Windows):

```sh
go build -o ngit ./cmd/ngit        # Windows: go build -o ngit.exe ./cmd/ngit
```

Cross-compiled release binaries: `make release` (linux/darwin/windows, amd64+arm64),
written to `dist/` (`ngit-<os>-<arch>[.exe]`).

## Quick start

```sh
ngit                       # open the TUI
ngit create my-project     # local repo + GitHub repo + first push
ngit update                # commit & push everything that belongs to the repo
ngit status                # branch, remote, ahead/behind, changed files
```

## CLI commands

| Command | Description |
| --- | --- |
| `ngit` | open the TUI (or `ngit <dir>` to start in that directory) |
| `ngit update` | stage, commit and push all repository files (`-m` message, `--no-push`) |
| `ngit create [name]` | create a local + GitHub repository (`--path`, `--public/--private/--internal`, `-d`, `-g`, `-l`, `--readme`, `--push`) |
| `ngit init [dir]` | initialize a git repository and ensure a git identity |
| `ngit status` | branch, remote, ahead/behind, last commit, changed files |
| `ngit push` | push commits to `origin` |
| `ngit select` | open the TUI directly on the file selector (`--path`) |
| `ngit clone <owner/repo> [dir]` | clone a repository |
| `ngit list` | list your GitHub repositories (`--search`, `--limit`) |
| `ngit auth [login]` | check GitHub CLI authentication / log in |
| `ngit version` | print version |

Run `ngit <command> --help` for the full flag list of any command.

## The TUI

```
nNightGit · Home
Hello, nNight!  Manage your GitHub repositories from the terminal.

❯  Open repository      choose any local directory
   Create repository    new GitHub repo with settings
   Account repositories  browse, clone and manage your repos
   Repository status    /home/you/projects/my-app
   Select files         choose what belongs to the repository
   Quit
```

| Key | Where | Action |
| --- | --- | --- |
| `↑↓` / `jk` | everywhere | move |
| `enter` | everywhere | select / run |
| `esc` | everywhere | go back |
| `?` | everywhere | help overlay |
| `ctrl+c` | everywhere | quit |
| `q` | home, log | quit / go back |
| `n`, `.`, `~`, `l`, `h` | directory picker | new dir, toggle hidden, home, descend, parent |
| `space` | file tree | include / exclude a file or directory |
| `r` | file tree, status, repo list, remote browser | rescan / refresh |
| `g`, `G` | any list | jump to top / bottom |
| `u`, `p`, `f` | status | update (commit+push), push, select files |
| `/` | repo list | filter repositories (matches name, owner, description) |
| `enter` | repo list | repository details |
| `c`, `b`, `o` | repo list | clone to…, browse files, open in browser |
| `j`, `k`, `enter` | repository details | choose and run an action (clone, browse, edit, open, star, delete) |
| `d` | remote browser, file preview | download file or directory |
| `tab` / `shift+tab`, `←→` | create/edit forms | move between fields, change options |

Long operations (create, clone, push, update, download) run on a streaming
output screen — you see every line as it happens.

## How file inclusion works

The repository's `.gitignore` is the single source of truth:

- **Excluding** a file appends an anchored pattern (`/build/`, `/secret.env`) to
  `.gitignore` and runs `git rm --cached` on it.
- **Including** a file appends a `!` negation to the ignoring source file
  (e.g. `!/debug.log` under `*.log`) and re-stages it with `git add`.
- The tree is re-scanned after every toggle, so what you see is exactly what
  `git status` and `ngit update` will commit.

Because inclusion is expressed in `.gitignore`, it is versioned with the project
and behaves identically for anyone who clones it.

## Configuration

State lives in `~/.config/ngit/config.json`:

```json
{
  "recent": ["/home/you/projects/my-app"],
  "last_repo": "/home/you/projects/my-app",
  "defaults": {
    "visibility": "private",
    "description": "",
    "license": "MIT",
    "gitignore": "Go",
    "add_readme": true,
    "push_after_create": true
  }
}
```

Defaults are pre-filled in the `ngit create` form and used by the CLI when a
flag is omitted.

## Development

```sh
make build     # build bin/ngit
make test      # go test ./...
make vet       # go vet ./...
make fmt       # gofmt -w .
make release   # cross-compile dist/ binaries
```

Layout: `cmd/ngit` (entry point) · `internal/cli` (cobra commands) ·
`internal/tui` (Bubble Tea screens) · `internal/ops` (operations shared by both
front-ends) · `internal/git`, `internal/gh` (process wrappers) ·
`internal/ignore` (`.gitignore` analysis/editing) · `internal/config`,
`internal/fsutil`, `internal/textutil`.

## License

MIT (or as specified in the repository's `LICENSE`).
