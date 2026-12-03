// Package gh wraps the GitHub CLI (gh) for nNightGit.
package gh

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	git "github.com/nNightBMO/ngit/internal/git"
)

// ExecError carries gh's output for better messages.
type ExecError struct {
	Args   []string
	Stderr string
}

func (e *ExecError) Error() string {
	s := strings.TrimSpace(e.Stderr)
	if s == "" {
		return "gh " + strings.Join(e.Args, " ") + " failed"
	}
	return s
}

// Available reports whether the gh binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

// run executes gh in dir (optional) and returns stdout.
func run(dir string, stdin *os.File, args ...string) ([]byte, error) {
	out, code, err := runCode(dir, stdin, args...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, &ExecError{Args: args, Stderr: string(out)}
	}
	return out, nil
}

// runCode executes gh, capturing combined output; code is the exit code.
func runCode(dir string, stdin *os.File, args ...string) ([]byte, int, error) {
	cmd := exec.Command("gh", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != nil {
		cmd.Stdin = stdin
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
		return nil, -1, fmt.Errorf("gh %s: %w", strings.Join(args, " "), err)
	}
	return buf.Bytes(), 0, nil
}

// User is the authenticated GitHub account.
type User struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Viewer returns the authenticated user (calls the GitHub API).
func Viewer() (*User, error) {
	out, err := run("", nil, "api", "user")
	if err != nil {
		return nil, fmt.Errorf("gh is not authenticated (run 'ngit auth login'): %w", err)
	}
	var u User
	if err := json.Unmarshal(out, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// LoginInteractive runs the interactive gh login flow in the real terminal.
func LoginInteractive() error {
	cmd := exec.Command("gh", "auth", "login")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// --- repositories -----------------------------------------------------------

type rawRepo struct {
	Name  string `json:"name"`
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	Description     string `json:"description"`
	Visibility      string `json:"visibility"`
	URL             string `json:"url"`
	UpdatedAt       string `json:"updatedAt"`
	PushedAt        string `json:"pushedAt"`
	IsPrivate       bool   `json:"isPrivate"`
	IsArchived      bool   `json:"isArchived"`
	IsFork          bool   `json:"isFork"`
	StargazerCount  int    `json:"stargazerCount"`
	ForkCount       int    `json:"forkCount"`
	PrimaryLanguage *struct {
		Name string `json:"name"`
	} `json:"primaryLanguage"`
	DefaultBranchRef *struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
}

// Repo is a repository summary (from gh repo list).
type Repo struct {
	Name        string
	Owner       string
	Description string
	Visibility  string
	URL         string
	UpdatedAt   string
	PushedAt    string
	IsPrivate   bool
	IsArchived  bool
	IsFork      bool
	Stars       int
	Forks       int
	Language    string
	Branch      string
}

// FullName returns "owner/name".
func (r Repo) FullName() string { return r.Owner + "/" + r.Name }

const listFields = "name,owner,description,visibility,updatedAt,pushedAt,url," +
	"isPrivate,isArchived,isFork,stargazerCount,forkCount,primaryLanguage,defaultBranchRef"

// ListRepos lists repositories of the authenticated user.
func ListRepos(limit int) ([]Repo, error) {
	if limit <= 0 {
		limit = 100
	}
	out, err := run("", nil, "repo", "list", "--limit", fmt.Sprint(limit), "--json", listFields)
	if err != nil {
		return nil, err
	}
	var raw []rawRepo
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	repos := make([]Repo, 0, len(raw))
	for _, rr := range raw {
		r := Repo{
			Name:        rr.Name,
			Owner:       rr.Owner.Login,
			Description: rr.Description,
			Visibility:  rr.Visibility,
			URL:         rr.URL,
			UpdatedAt:   rr.UpdatedAt,
			PushedAt:    rr.PushedAt,
			IsPrivate:   rr.IsPrivate,
			IsArchived:  rr.IsArchived,
			IsFork:      rr.IsFork,
			Stars:       rr.StargazerCount,
			Forks:       rr.ForkCount,
		}
		if rr.PrimaryLanguage != nil {
			r.Language = rr.PrimaryLanguage.Name
		}
		if rr.DefaultBranchRef != nil {
			r.Branch = rr.DefaultBranchRef.Name
		}
		repos = append(repos, r)
	}
	return repos, nil
}

const viewFields = "nameWithOwner,description,visibility,url,defaultBranchRef," +
	"primaryLanguage,stargazerCount,forkCount,updatedAt,pushedAt,isArchived,isFork," +
	"licenseInfo,repositoryTopics,homepageUrl,isEmpty,issues,pullRequests,watchers," +
	"hasIssuesEnabled,hasWikiEnabled,hasProjectsEnabled"

// Detail is the full repository info (from gh repo view).
type Detail struct {
	NameWithOwner string
	Description   string
	Visibility    string
	URL           string
	Branch        string
	Language      string
	Stars         int
	Forks         int
	Watchers      int
	Issues        int
	PullRequests  int
	UpdatedAt     string
	PushedAt      string
	IsArchived    bool
	IsFork        bool
	IsEmpty       bool
	License       string
	Homepage      string
	Topics        []string
	IssuesOn      bool
	WikiOn        bool
	ProjectsOn    bool
}

// View fetches full repository details.
func View(owner, name string) (*Detail, error) {
	out, err := run("", nil, "repo", "view", owner+"/"+name, "--json", viewFields)
	if err != nil {
		return nil, err
	}
	var raw struct {
		NameWithOwner    string `json:"nameWithOwner"`
		Description      string `json:"description"`
		Visibility       string `json:"visibility"`
		URL              string `json:"url"`
		DefaultBranchRef *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
		PrimaryLanguage *struct {
			Name string `json:"name"`
		} `json:"primaryLanguage"`
		StargazerCount int `json:"stargazerCount"`
		ForkCount      int `json:"forkCount"`
		Watchers       struct {
			TotalCount int `json:"totalCount"`
		} `json:"watchers"`
		Issues struct {
			TotalCount int `json:"totalCount"`
		} `json:"issues"`
		PullRequests struct {
			TotalCount int `json:"totalCount"`
		} `json:"pullRequests"`
		UpdatedAt   string `json:"updatedAt"`
		PushedAt    string `json:"pushedAt"`
		IsArchived  bool   `json:"isArchived"`
		IsFork      bool   `json:"isFork"`
		IsEmpty     bool   `json:"isEmpty"`
		LicenseInfo *struct {
			Name string `json:"name"`
		} `json:"licenseInfo"`
		HomepageURL        string          `json:"homepageUrl"`
		RepositoryTopics   json.RawMessage `json:"repositoryTopics"`
		HasIssuesEnabled   bool            `json:"hasIssuesEnabled"`
		HasWikiEnabled     bool            `json:"hasWikiEnabled"`
		HasProjectsEnabled bool            `json:"hasProjectsEnabled"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	d := &Detail{
		NameWithOwner: raw.NameWithOwner,
		Description:   raw.Description,
		Visibility:    raw.Visibility,
		URL:           raw.URL,
		Stars:         raw.StargazerCount,
		Forks:         raw.ForkCount,
		Watchers:      raw.Watchers.TotalCount,
		Issues:        raw.Issues.TotalCount,
		PullRequests:  raw.PullRequests.TotalCount,
		UpdatedAt:     raw.UpdatedAt,
		PushedAt:      raw.PushedAt,
		IsArchived:    raw.IsArchived,
		IsFork:        raw.IsFork,
		IsEmpty:       raw.IsEmpty,
		Homepage:      raw.HomepageURL,
	}
	if raw.DefaultBranchRef != nil {
		d.Branch = raw.DefaultBranchRef.Name
	}
	if raw.PrimaryLanguage != nil {
		d.Language = raw.PrimaryLanguage.Name
	}
	if raw.LicenseInfo != nil {
		d.License = raw.LicenseInfo.Name
	}
	d.Topics = parseTopics(raw.RepositoryTopics)
	d.IssuesOn = raw.HasIssuesEnabled
	d.WikiOn = raw.HasWikiEnabled
	d.ProjectsOn = raw.HasProjectsEnabled
	return d, nil
}

// parseTopics accepts both [{"name":...}] and {"nodes":[{"name":...}]} shapes.
func parseTopics(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var flat []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &flat); err == nil {
		out := make([]string, 0, len(flat))
		for _, t := range flat {
			out = append(out, t.Name)
		}
		return out
	}
	var wrapped struct {
		Nodes []struct {
			Topic struct {
				Name string `json:"name"`
			} `json:"topic"`
			Name string `json:"name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil {
		out := make([]string, 0, len(wrapped.Nodes))
		for _, t := range wrapped.Nodes {
			if t.Topic.Name != "" {
				out = append(out, t.Topic.Name)
			} else {
				out = append(out, t.Name)
			}
		}
		return out
	}
	return nil
}

// CreateOpts configures gh repo create.
type CreateOpts struct {
	Name        string // repository name
	Dir         string // local source directory (absolute)
	Visibility  string // private | public | internal
	Description string
	Push        bool
	RemoteName  string // default "origin"
}

// Create creates the GitHub repository from a local directory.
func Create(opts CreateOpts) error {
	if opts.RemoteName == "" {
		opts.RemoteName = "origin"
	}
	args := []string{"repo", "create"}
	if opts.Name != "" {
		args = append(args, opts.Name)
	}
	args = append(args, "--source", opts.Dir, "--remote", opts.RemoteName)
	switch opts.Visibility {
	case "public":
		args = append(args, "--public")
	case "internal":
		args = append(args, "--internal")
	default:
		args = append(args, "--private")
	}
	if opts.Description != "" {
		args = append(args, "--description", opts.Description)
	}
	if opts.Push {
		args = append(args, "--push")
	}
	_, err := run("", nil, args...)
	return err
}

// EditOpts carries only the fields that should change (nil = unchanged).
type EditOpts struct {
	Description    *string
	Visibility     *string // public | private | internal
	Homepage       *string
	EnableIssues   *bool
	EnableWiki     *bool
	EnableProjects *bool
	DefaultBranch  *string
	Rename         *string // via API (gh repo edit has no rename in all versions)
	Archive        *bool   // via API
}

// Edit updates repository settings.
func Edit(owner, name string, e EditOpts) error {
	full := owner + "/" + name
	var args []string
	needGhEdit := e.Description != nil || e.Visibility != nil || e.Homepage != nil ||
		e.EnableIssues != nil || e.EnableWiki != nil || e.EnableProjects != nil ||
		e.DefaultBranch != nil
	if needGhEdit {
		args = []string{"repo", "edit", full}
		if e.Description != nil {
			args = append(args, "--description", *e.Description)
		}
		if e.Visibility != nil {
			args = append(args, "--visibility", *e.Visibility, "--accept-visibility-change-consequences")
		}
		if e.Homepage != nil {
			args = append(args, "--homepage", *e.Homepage)
		}
		if e.EnableIssues != nil {
			args = append(args, fmt.Sprintf("--enable-issues=%v", *e.EnableIssues))
		}
		if e.EnableWiki != nil {
			args = append(args, fmt.Sprintf("--enable-wiki=%v", *e.EnableWiki))
		}
		if e.EnableProjects != nil {
			args = append(args, fmt.Sprintf("--enable-projects=%v", *e.EnableProjects))
		}
		if e.DefaultBranch != nil && *e.DefaultBranch != "" {
			args = append(args, "--default-branch", *e.DefaultBranch)
		}
		if _, err := run("", nil, args...); err != nil {
			return err
		}
	}
	if e.Rename != nil && *e.Rename != "" && *e.Rename != name {
		if _, err := run("", nil, "api", "-X", "PATCH",
			"repos/"+full, "-f", "name="+*e.Rename); err != nil {
			return err
		}
	}
	if e.Archive != nil {
		if _, err := run("", nil, "api", "-X", "PATCH",
			"repos/"+full, "-f", fmt.Sprintf("archived=%t", *e.Archive)); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes a repository (caller must confirm with the user first).
func Delete(owner, name string) error {
	_, err := run("", nil, "repo", "delete", owner+"/"+name, "--yes")
	return err
}

// IsStarred reports whether the repository is starred by the authenticated user.
func IsStarred(owner, name string) (bool, error) {
	_, code, err := runCode("", nil, "api", "/user/starred/"+owner+"/"+name)
	if err != nil {
		return false, err
	}
	if code == 0 {
		return true, nil
	}
	if code == 404 {
		return false, nil
	}
	return false, fmt.Errorf("gh api /user/starred: exit %d", code)
}

// SetStar stars or unstars a repository.
func SetStar(owner, name string, on bool) error {
	method := "-X"
	op := "PUT"
	if !on {
		op = "DELETE"
	}
	_, err := run("", nil, "api", method, op, "/user/starred/"+owner+"/"+name)
	return err
}

// OpenWeb opens the repository in the browser (falls back to printing the URL).
func OpenWeb(owner, name string) (string, error) {
	full := owner + "/" + name
	_, code, err := runCode("", nil, "repo", "view", full, "--web")
	if err == nil && code == 0 {
		return "https://github.com/" + full, nil
	}
	return "https://github.com/" + full, nil
}

// Clone clones a repository into dir (created if needed).
func Clone(dir, owner, name string) error {
	dest := filepath.Join(dir, name)
	_, err := run(dir, nil, "repo", "clone", owner+"/"+name, dest)
	return err
}

// --- contents ----------------------------------------------------------------

// Entry is a repository file/directory entry.
type Entry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Type        string `json:"type"` // file | dir | symlink | submodule
	Size        int64  `json:"size"`
	SHA         string `json:"sha"`
	DownloadURL string `json:"download_url"`
}

func escapePath(p string) string {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// ListContents lists a directory (path "" = repository root).
func ListContents(owner, name, path, ref string) ([]Entry, error) {
	args := []string{"api"}
	if ref != "" {
		args = append(args, "-f", "ref="+ref)
	}
	args = append(args, "repos/"+owner+"/"+name+"/contents/"+escapePath(path))
	out, err := run("", nil, args...)
	if err != nil {
		return nil, err
	}
	// A file path returns a single object instead of an array.
	if len(out) > 0 && out[0] == '{' {
		var e Entry
		if err := json.Unmarshal(out, &e); err != nil {
			return nil, err
		}
		return []Entry{e}, nil
	}
	var entries []Entry
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// RawContent returns the raw bytes of a file.
func RawContent(owner, name, path, ref string) ([]byte, error) {
	args := []string{"api", "-H", "Accept: application/vnd.github.raw"}
	if ref != "" {
		args = append(args, "-f", "ref="+ref)
	}
	args = append(args, "repos/"+owner+"/"+name+"/contents/"+escapePath(path))
	return run("", nil, args...)
}

// ViewURL returns nameWithOwner and the HTML URL of a repository
// (a plain name resolves to the authenticated account).
func ViewURL(name string) (string, string, error) {
	out, err := run("", nil, "repo", "view", name, "--json", "nameWithOwner,url")
	if err != nil {
		return "", "", err
	}
	var raw struct {
		NameWithOwner string `json:"nameWithOwner"`
		URL           string `json:"url"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return "", "", err
	}
	return raw.NameWithOwner, raw.URL, nil
}

// --- templates ---------------------------------------------------------------

// GitignoreTemplate fetches a .gitignore template from github/gitignore.
func GitignoreTemplate(template string) ([]byte, error) {
	return run("", nil, "api", "-H", "Accept: application/vnd.github.raw",
		"repos/github/gitignore/contents/"+url.PathEscape(template+".gitignore"))
}

// LicenseText fetches a license body by SPDX key.
func LicenseText(spdxKey string) (string, error) {
	out, err := run("", nil, "api", "licenses/"+url.PathEscape(strings.ToLower(spdxKey)))
	if err != nil {
		return "", err
	}
	var lic struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(out, &lic); err != nil {
		return "", err
	}
	if lic.Body == "" {
		return "", fmt.Errorf("license %q has no body", spdxKey)
	}
	return lic.Body, nil
}

// EnsureGitIdentity makes sure git has user.name/user.email, deriving missing
// values from the GitHub account. Returns whether it configured anything.
func EnsureGitIdentity(dir string) (bool, error) {
	name, email, err := git.Identity(dir)
	if err != nil {
		return false, err
	}
	if name != "" && email != "" {
		return false, nil
	}
	u, err := Viewer()
	if err != nil {
		return false, fmt.Errorf(
			"git identity is not configured and gh is not authenticated: %w", err)
	}
	if name == "" {
		if u.Name != "" {
			name = u.Name
		} else {
			name = u.Login
		}
	}
	if email == "" {
		email = fmt.Sprintf("%d+%s@users.noreply.github.com", u.ID, u.Login)
	}
	if err := git.SetIdentity(dir, name, email); err != nil {
		return false, err
	}
	return true, nil
}
