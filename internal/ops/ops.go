// Package ops contains the long-running operations shared by the CLI and TUI.
package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/nNightBMO/ngit/internal/fsutil"
	"github.com/nNightBMO/ngit/internal/gh"
	git "github.com/nNightBMO/ngit/internal/git"
)

// Emit receives progress/output lines from an operation.
type Emit func(string)

func discard(string) {}

// --- update -----------------------------------------------------------------

// Update stages everything per .gitignore, commits and pushes.
func Update(root, message string, noPush bool, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	if err := ensureIdentity(root, emit); err != nil {
		return err
	}
	if err := git.AddAll(root); err != nil {
		return err
	}
	changes, err := git.Status(root)
	if err != nil {
		return err
	}

	committed := false
	if len(changes) > 0 {
		msg := message
		if msg == "" {
			msg = "ngit update: " + time.Now().Format("2006-01-02 15:04")
		}
		hash, err := git.Commit(root, msg)
		if err != nil {
			return err
		}
		committed = true
		emit(fmt.Sprintf("Committed %s %q (%d file(s))", hash, msg, len(changes)))
	} else {
		emit("Nothing to commit, working tree clean.")
	}

	if noPush {
		return nil
	}
	if !git.HasRemote(root, "origin") {
		if committed {
			return errors.New("committed locally, but no remote 'origin' is configured — " +
				"create one with 'ngit create' or run 'git remote add origin <url>'")
		}
		return nil
	}
	hasCommits := true
	if _, _, _, err := git.LastCommit(root); err != nil {
		hasCommits = false
	}
	ahead, behind, upOK, _ := git.AheadBehind(root)
	toPush := committed || (upOK && ahead > 0) || (!upOK && hasCommits)
	if !toPush {
		if behind > 0 {
			emit(fmt.Sprintf("Nothing to push (local is behind origin by %d commit(s) — pull first).", behind))
		} else {
			emit("Nothing to push, everything is up to date.")
		}
		return nil
	}
	emit("Pushing to origin ...")
	if err := git.Push(root); err != nil {
		return err
	}
	branch, _ := git.Branch(root)
	emit("Pushed to origin/" + branch)
	return nil
}

// Push pushes the current branch (no commit).
func Push(root string, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	if _, _, _, err := git.LastCommit(root); err != nil {
		return errors.New("no commits yet — run 'ngit update' first")
	}
	if !git.HasRemote(root, "origin") {
		return errors.New("no remote 'origin' configured — create one with 'ngit create'")
	}
	if err := git.Push(root); err != nil {
		return err
	}
	branch, _ := git.Branch(root)
	emit("Pushed to origin/" + branch)
	return nil
}

func ensureIdentity(root string, emit Emit) error {
	configured, err := gh.EnsureGitIdentity(root)
	if err != nil {
		return err
	}
	if configured {
		emit("Configured git identity from your GitHub account")
	}
	return nil
}

// --- create -----------------------------------------------------------------

// CreateOptions is the fully resolved creation request.
type CreateOptions struct {
	Dir         string // absolute local directory
	Name        string // repository name (may include "owner/")
	Visibility  string // private | public | internal
	Description string
	License     string
	Gitignore   string
	Readme      bool
	Push        bool
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Validate checks the options the way both front-ends should.
func (o *CreateOptions) Validate() error {
	if o.Dir == "" {
		return errors.New("no directory specified")
	}
	if o.Name == "" {
		return errors.New("no repository name specified")
	}
	if !strings.Contains(o.Name, "/") && !nameRe.MatchString(o.Name) {
		return fmt.Errorf("invalid repository name %q (allowed: letters, digits, '.', '_', '-')", o.Name)
	}
	switch o.Visibility {
	case "private", "public", "internal":
	default:
		return fmt.Errorf("invalid visibility %q", o.Visibility)
	}
	return nil
}

// Create prepares the local repository (init/scaffold/commit), creates the
// GitHub repository and optionally pushes.
func Create(o CreateOptions, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	if err := o.Validate(); err != nil {
		return err
	}
	abs := o.Dir
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}

	if git.IsRepo(abs) {
		root, err := git.Root(abs)
		if err != nil {
			return err
		}
		if !fsutil.SamePath(root, abs) {
			return fmt.Errorf("directory is inside another repository (%s) — nested repositories are not supported", root)
		}
	} else {
		emit("Initializing git repository (branch main)")
		if err := git.Init(abs); err != nil {
			return err
		}
	}
	if err := ensureIdentity(abs, emit); err != nil {
		return err
	}

	// Scaffolding (only when missing).
	if o.Readme && !fsutil.HasReadme(abs) {
		content := "# " + filepath.Base(abs) + "\n"
		if o.Description != "" {
			content += "\n" + o.Description + "\n"
		}
		if err := os.WriteFile(filepath.Join(abs, "README.md"), []byte(content), 0o644); err != nil {
			return err
		}
		emit("Created README.md")
	}
	if o.Gitignore != "" && !fsutil.HasGitignore(abs) {
		data, err := gh.GitignoreTemplate(o.Gitignore)
		if err != nil {
			emit(fmt.Sprintf("Warning: gitignore template %q unavailable: %v", o.Gitignore, err))
		} else if err := os.WriteFile(filepath.Join(abs, ".gitignore"), data, 0o644); err != nil {
			return err
		} else {
			emit("Created .gitignore (" + o.Gitignore + " template)")
		}
	}
	if o.License != "" && !fsutil.HasLicense(abs) {
		body, err := gh.LicenseText(o.License)
		if err != nil {
			emit(fmt.Sprintf("Warning: license %q unavailable: %v", o.License, err))
		} else {
			holder, _, _ := git.Identity(abs)
			year := fmt.Sprint(time.Now().Year())
			body = strings.ReplaceAll(body, "<year>", year)
			body = strings.ReplaceAll(body, "<copyright holders>", holder)
			body = strings.ReplaceAll(body, "<name of author>", holder)
			body = strings.ReplaceAll(body, "<fullname>", holder)
			if err := os.WriteFile(filepath.Join(abs, "LICENSE"), []byte(body), 0o644); err != nil {
				return err
			}
			emit("Created LICENSE (" + o.License + ")")
		}
	}

	// Commit whatever is new so there is something to push.
	if err := git.AddAll(abs); err != nil {
		return err
	}
	changes, err := git.Status(abs)
	if err != nil {
		return err
	}
	_, _, _, headErr := git.LastCommit(abs)
	committed := false
	if len(changes) > 0 {
		msg := "Initial commit"
		if headErr == nil {
			msg = "Prepare repository for GitHub"
		}
		emit("Committing: " + msg)
		if _, err := git.Commit(abs, msg); err != nil {
			return err
		}
		committed = true
	}
	hasCommits := headErr == nil || committed

	// Resolve the full owner/name so messages and the remote are correct
	// even when only a bare repository name was given.
	fullName := o.Name
	if !strings.Contains(fullName, "/") {
		if u, err := gh.Viewer(); err == nil && u != nil && u.Login != "" {
			fullName = u.Login + "/" + fullName
		}
	}

	doPush := o.Push && hasCommits
	emit(fmt.Sprintf("Creating github.com/%s (%s)", fullName, o.Visibility))
	if err := gh.Create(gh.CreateOpts{
		Name:        fullName,
		Dir:         abs,
		Visibility:  o.Visibility,
		Description: o.Description,
		Push:        doPush,
	}); err != nil {
		return err
	}
	emit("Repository created: https://github.com/" + fullName)

	// Make sure the remote exists even without a push.
	if !git.HasRemote(abs, "origin") {
		if _, url, err := gh.ViewURL(fullName); err == nil {
			_ = git.AddRemote(abs, "origin", strings.TrimSuffix(url, ".git")+".git")
		}
	}
	if doPush {
		emit("Pushing to origin ...")
		if err := git.Push(abs); err != nil {
			return fmt.Errorf("repository created, but push failed: %w", err)
		}
		emit("Pushed to origin/" + mustBranch(abs))
	} else if !hasCommits {
		emit("Directory has no files yet — add some and run 'ngit update'")
	} else {
		emit("Not pushed (--push=false)")
	}
	return nil
}

func mustBranch(root string) string {
	b, _ := git.Branch(root)
	return b
}

// --- clone / download -------------------------------------------------------

// Clone clones owner/name into destDir ("" = current directory).
func Clone(destDir, owner, name string, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	emit(fmt.Sprintf("Cloning github.com/%s/%s ...", owner, name))
	if err := gh.Clone(destDir, owner, name); err != nil {
		return err
	}
	emit("Cloned into " + filepath.Join(destDir, name))
	return nil
}

// DownloadFile fetches one repository file to dest (a file path).
func DownloadFile(owner, name, path, ref, dest string, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	data, err := gh.RawContent(owner, name, path, ref)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return err
	}
	emit(fmt.Sprintf("Saved %s (%d bytes)", dest, len(data)))
	return nil
}

// DownloadDir recursively downloads a repository directory into destDir.
func DownloadDir(owner, name, path, ref, destDir string, emit Emit) error {
	if emit == nil {
		emit = discard
	}
	entries, err := gh.ListContents(owner, name, path, ref)
	if err != nil {
		return err
	}
	count := 0
	var walk func(dir string, ents []gh.Entry) error
	walk = func(dir string, ents []gh.Entry) error {
		for _, e := range ents {
			switch e.Type {
			case "dir":
				sub, err := gh.ListContents(owner, name, e.Path, ref)
				if err != nil {
					return err
				}
				if err := walk(e.Path, sub); err != nil {
					return err
				}
			case "file":
				data, err := gh.RawContent(owner, name, e.Path, ref)
				if err != nil {
					return fmt.Errorf("%s: %w", e.Path, err)
				}
				rel := strings.TrimPrefix(e.Path, strings.Trim(path, "/"))
				rel = strings.TrimPrefix(rel, "/")
				dest := filepath.Join(destDir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(dest, data, 0o644); err != nil {
					return err
				}
				count++
				emit(fmt.Sprintf("Downloaded %s (%d bytes)", e.Path, len(data)))
			}
		}
		return nil
	}
	if err := walk(path, entries); err != nil {
		return err
	}
	emit(fmt.Sprintf("Done: %d file(s) saved to %s", count, destDir))
	return nil
}
