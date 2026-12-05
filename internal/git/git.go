// Package git wraps the git CLI for nNightGit.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNotRepo is returned when the directory is not inside a git repository.
var ErrNotRepo = errors.New("not a git repository")

// ErrNothingToCommit is returned when there is nothing to commit.
var ErrNothingToCommit = errors.New("nothing to commit")

// ErrNoRemote is returned when no remote is configured.
var ErrNoRemote = errors.New("no remote configured")

// ErrNoCommits is returned when the repository has no commits yet.
var ErrNoCommits = errors.New("repository has no commits yet")

// ExecError carries git's stderr for better messages.
type ExecError struct {
	Args   []string
	Stderr string
}

func (e *ExecError) Error() string {
	s := strings.TrimSpace(e.Stderr)
	if s == "" {
		return "git " + strings.Join(e.Args, " ") + " failed"
	}
	return s
}

// Available reports whether the git binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// run executes git in dir and returns stdout.
func run(dir string, stdin []byte, args ...string) ([]byte, error) {
	out, code, err := runCode(dir, stdin, args...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, &ExecError{Args: args, Stderr: string(out)}
	}
	return out, nil
}

// runCode executes git, capturing combined output; code is the exit code.
func runCode(dir string, stdin []byte, args ...string) ([]byte, int, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return buf.Bytes(), ee.ExitCode(), nil
		}
		return nil, -1, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return buf.Bytes(), 0, nil
}

// IsRepo reports whether dir is inside a git working tree.
func IsRepo(dir string) bool {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return false
	}
	out, err := run(dir, nil, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Root returns the repository work-tree root for dir.
func Root(dir string) (string, error) {
	if !IsRepo(dir) {
		return "", ErrNotRepo
	}
	out, err := run(dir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

// Init initializes a new repository with branch "main".
func Init(dir string) error {
	if _, err := run(dir, nil, "init", "-b", "main"); err != nil {
		return err
	}
	return nil
}

// Identity returns the configured user.name and user.email (empty if unset).
func Identity(dir string) (name, email string, err error) {
	out, code, e := runCode(dir, nil, "config", "user.name")
	if e != nil {
		return "", "", e
	}
	if code == 0 {
		name = strings.TrimSpace(string(out))
	}
	out, code, e = runCode(dir, nil, "config", "user.email")
	if e != nil {
		return "", "", e
	}
	if code == 0 {
		email = strings.TrimSpace(string(out))
	}
	return name, email, nil
}

// SetIdentity writes repository-local user.name and user.email.
func SetIdentity(dir, name, email string) error {
	if _, err := run(dir, nil, "config", "user.name", name); err != nil {
		return err
	}
	if _, err := run(dir, nil, "config", "user.email", email); err != nil {
		return err
	}
	return nil
}

// Change is a single entry of `git status --porcelain`.
type Change struct {
	Path   string
	Origin string // rename/copy source path
	X, Y   byte
}

// Staged reports whether the change is staged.
func (c Change) Staged() bool { return c.X != ' ' && c.X != '?' }

// Unstaged reports whether the change is unstaged.
func (c Change) Unstaged() bool { return c.Y != ' ' && c.Y != '?' }

// Untracked reports whether the path is untracked.
func (c Change) Untracked() bool { return c.X == '?' && c.Y == '?' }

// Conflicted reports whether the change is a merge conflict.
func (c Change) Conflicted() bool {
	return c.X == 'U' || c.Y == 'U' ||
		(c.X == 'A' && c.Y == 'A') || (c.X == 'D' && c.Y == 'D')
}

// Kind returns a short human label for the change.
func (c Change) Kind() string {
	switch {
	case c.Conflicted():
		return "conflict"
	case c.Untracked():
		return "untracked"
	case c.X == 'R' || c.Y == 'R':
		return "renamed"
	case c.Staged() && c.Unstaged():
		return "modified"
	case c.Staged():
		switch c.X {
		case 'A':
			return "added"
		case 'D':
			return "deleted"
		default:
			return "staged"
		}
	case c.Y == 'D':
		return "deleted"
	default:
		return "modified"
	}
}

// Status returns working-tree changes (porcelain v1, -z).
func Status(dir string) ([]Change, error) {
	out, err := run(dir, nil, "status", "--porcelain=v1", "-z", "-uall")
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	fields := bytes.Split(out, []byte{0})
	var changes []Change
	for i := 0; i < len(fields); i++ {
		rec := string(fields[i])
		if len(rec) < 3 {
			continue
		}
		c := Change{X: rec[0], Y: rec[1], Path: rec[3:]}
		if (c.X == 'R' || c.X == 'C' || c.Y == 'R' || c.Y == 'C') && i+1 < len(fields) {
			c.Origin = string(fields[i+1])
			i++
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// IsClean reports whether the working tree has no changes.
func IsClean(dir string) (bool, error) {
	changes, err := Status(dir)
	if err != nil {
		return false, err
	}
	return len(changes) == 0, nil
}

// Branch returns the current branch name (short hash when detached).
func Branch(dir string) (string, error) {
	out, err := run(dir, nil, "symbolic-ref", "--short", "-q", "HEAD")
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	out, err = run(dir, nil, "rev-parse", "--short", "HEAD")
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	return "", nil // unborn branch with no commits yet
}

// Upstream returns the upstream branch (e.g. "origin/main"), if any.
func Upstream(dir string) (string, error) {
	out, err := run(dir, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return "", fmt.Errorf("no upstream")
	}
	return strings.TrimSpace(string(out)), nil
}

// AheadBehind returns commits ahead/behind the upstream.
func AheadBehind(dir string) (ahead, behind int, ok bool, err error) {
	out, err := run(dir, nil, "rev-list", "--left-right", "--count", "@{u}...HEAD")
	if err != nil {
		return 0, 0, false, nil // no upstream is not a hard error
	}
	parts := strings.Fields(strings.TrimSpace(string(out)))
	if len(parts) != 2 {
		return 0, 0, false, nil
	}
	behind, _ = strconv.Atoi(parts[0])
	ahead, _ = strconv.Atoi(parts[1])
	return ahead, behind, true, nil
}

// LastCommit returns the short hash, subject and date of HEAD.
func LastCommit(dir string) (hash, subject, date string, err error) {
	out, err := run(dir, nil, "log", "-1", "--format=%h%x00%s%x00%ci")
	if err != nil {
		return "", "", "", ErrNoCommits
	}
	parts := strings.Split(strings.TrimRight(string(out), "\r\n"), "\x00")
	if len(parts) != 3 {
		return "", "", "", ErrNoCommits
	}
	return parts[0], parts[1], parts[2], nil
}

// RecentCommits returns up to n recent commits as "hash|subject|date".
func RecentCommits(dir string, n int) ([][3]string, error) {
	out, err := run(dir, nil, "log", "-n", strconv.Itoa(n), "--format=%h%x00%s%x00%cr")
	if err != nil {
		return nil, ErrNoCommits
	}
	var res [][3]string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r") // tolerate CRLF output
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) == 3 {
			res = append(res, [3]string{parts[0], parts[1], parts[2]})
		}
	}
	return res, nil
}

// RemoteURL returns the URL of the named remote.
func RemoteURL(dir, name string) (string, error) {
	out, err := run(dir, nil, "remote", "get-url", name)
	if err != nil {
		return "", fmt.Errorf("remote %q not configured", name)
	}
	return strings.TrimSpace(string(out)), nil
}

// HasRemote reports whether the named remote exists.
func HasRemote(dir, name string) bool {
	_, err := RemoteURL(dir, name)
	return err == nil
}

// AddRemote adds a remote.
func AddRemote(dir, name, url string) error {
	_, err := run(dir, nil, "remote", "add", name, url)
	return err
}

// AddAll stages everything (respects .gitignore).
func AddAll(dir string) error {
	_, err := run(dir, nil, "add", "-A")
	return err
}

// Add stages the given paths.
func Add(dir string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"add", "--"}, paths...)
	_, err := run(dir, nil, args...)
	return err
}

// RmCached removes paths from the index without touching the working tree.
func RmCached(dir string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"rm", "-r", "-q", "--cached", "--"}, paths...)
	_, err := run(dir, nil, args...)
	return err
}

// Commit creates a commit and returns its short hash.
func Commit(dir, message string) (string, error) {
	_, err := run(dir, nil, "commit", "-q", "-m", message)
	if err != nil {
		var ee *ExecError
		if errors.As(err, &ee) {
			low := strings.ToLower(ee.Stderr)
			if strings.Contains(low, "nothing to commit") ||
				strings.Contains(low, "no changes added to commit") {
				return "", ErrNothingToCommit
			}
		}
		return "", err
	}
	out, err := run(dir, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", nil // commit succeeded, hash unknown
	}
	return strings.TrimSpace(string(out)), nil
}

// Push pushes the current branch, setting upstream on first push.
func Push(dir string) error {
	if !HasRemote(dir, "origin") {
		return ErrNoRemote
	}
	if _, err := Upstream(dir); err == nil {
		_, err = run(dir, nil, "push")
		return err
	}
	_, err := run(dir, nil, "push", "-u", "origin", "HEAD")
	return err
}

// TrackedFiles returns the set of paths tracked by git (repo-root relative).
func TrackedFiles(dir string) (map[string]bool, error) {
	out, err := run(dir, nil, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool)
	for _, p := range bytes.Split(out, []byte{0}) {
		if len(p) > 0 {
			set[string(p)] = true
		}
	}
	return set, nil
}

// IgnoreMatch describes why a path is ignored.
type IgnoreMatch struct {
	Source  string // file containing the matching pattern
	Line    int    // 1-based line number (0 if unknown)
	Pattern string
}

// CheckIgnored reports which of the given root-relative paths are ignored.
// Paths not present in the result are not ignored (this consults the index,
// so tracked files are reported as not ignored even when a pattern matches).
func CheckIgnored(dir string, paths []string) (map[string]IgnoreMatch, error) {
	res := make(map[string]IgnoreMatch)
	if len(paths) == 0 {
		return res, nil
	}
	var sb strings.Builder
	for _, p := range paths {
		sb.WriteString(p)
		sb.WriteByte(0)
	}
	out, code, err := runCode(dir, []byte(sb.String()), "check-ignore", "-v", "--stdin", "-z")
	if err != nil {
		return nil, err
	}
	if code != 0 && code != 1 { // 1 = nothing ignored
		return nil, &ExecError{Args: []string{"check-ignore"}, Stderr: string(out)}
	}
	fields := bytes.Split(out, []byte{0})
	for i := 0; i+3 < len(fields); i += 4 {
		src := string(fields[i])
		line, _ := strconv.Atoi(string(fields[i+1]))
		pat := string(fields[i+2])
		if strings.HasPrefix(pat, "!") {
			// Last matching pattern is a negation: the path is NOT ignored.
			continue
		}
		res[string(fields[i+3])] = IgnoreMatch{
			Source:  src,
			Line:    line,
			Pattern: pat,
		}
	}
	return res, nil
}
