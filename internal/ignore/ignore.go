// Package ignore implements the file-selection model of nNightGit:
// which files belong to a repository is controlled by the repository's
// .gitignore, while application state lives in the ngit JSON config.
package ignore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nNightBMO/ngit/internal/fsutil"
	git "github.com/nNightBMO/ngit/internal/git"
)

// Item is a path the user wants to include in or exclude from the repository.
type Item struct {
	Rel   string // slash-separated, relative to the repository root
	IsDir bool
}

// State is a snapshot of the repository's file inclusion status.
type State struct {
	Root      string
	Entries   []fsutil.Entry
	Tracked   map[string]bool
	Ignored   map[string]git.IgnoreMatch
	Truncated bool
}

// Analyze scans the repository and computes tracked/ignored status for
// every entry in one batch.
func Analyze(root string) (*State, error) {
	entries, err := fsutil.Scan(root)
	if err != nil {
		return nil, err
	}
	tracked, err := git.TrackedFiles(root)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		paths = append(paths, e.Rel)
	}
	ignored, err := git.CheckIgnored(root, paths)
	if err != nil {
		return nil, err
	}
	return &State{
		Root:      root,
		Entries:   entries,
		Tracked:   tracked,
		Ignored:   ignored,
		Truncated: len(entries) >= fsutil.MaxScanEntries,
	}, nil
}

// Included reports whether the path belongs to the repository.
func (s *State) Included(rel string) bool {
	_, ig := s.Ignored[rel]
	return !ig
}

// TrackedUnder reports whether git tracks the path (or anything below it).
func (s *State) TrackedUnder(rel string) bool {
	if s.Tracked[rel] {
		return true
	}
	prefix := rel + "/"
	for p := range s.Tracked {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// Counts returns included and ignored entry counts.
func (s *State) Counts() (included, ignored int) {
	for _, e := range s.Entries {
		if s.Included(e.Rel) {
			included++
		} else {
			ignored++
		}
	}
	return
}

// Editor applies include/exclude changes to .gitignore and the git index.
type Editor struct {
	Root string
}

func (ed *Editor) gitignorePath() string {
	return filepath.Join(ed.Root, ".gitignore")
}

func readLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" {
		return nil, nil
	}
	lines := strings.Split(s, "\n")
	// Tolerate CRLF line endings (Windows checkouts with core.autocrlf).
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines, nil
}

func writeLines(path string, lines []string) error {
	var s string
	if len(lines) > 0 {
		s = strings.Join(lines, "\n") + "\n"
	}
	return os.WriteFile(path, []byte(s), 0o644)
}

func appendLine(path, line string) error {
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if l == line {
			return nil // already present
		}
	}
	return writeLines(path, append(lines, line))
}

// escapePath escapes glob metacharacters so the pattern matches a literal path.
func escapePath(rel string) string {
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		s = strings.ReplaceAll(s, "*", `\*`)
		s = strings.ReplaceAll(s, "?", `\?`)
		s = strings.ReplaceAll(s, "[", `\[`)
		s = strings.ReplaceAll(s, "]", `\]`)
		segs[i] = s
	}
	return strings.Join(segs, "/")
}

// anchored renders the exclude pattern we write for an item.
func anchored(it Item) string {
	p := "/" + escapePath(it.Rel)
	if it.IsDir {
		p += "/"
	}
	return p
}

// ancestors returns the parent directories of rel (shallow first).
func ancestors(rel string) []Item {
	segs := strings.Split(rel, "/")
	out := make([]Item, 0, len(segs))
	for i := 1; i < len(segs); i++ {
		out = append(out, Item{Rel: strings.Join(segs[:i], "/"), IsDir: true})
	}
	return out
}

// Exclude removes items from the repository: it appends anchored patterns to
// .gitignore and untracks anything git currently tracks.
func (ed *Editor) Exclude(st *State, items []Item) error {
	gi := ed.gitignorePath()
	lines, err := readLines(gi)
	if err != nil {
		return err
	}
	changed := false
	for _, it := range items {
		pat := anchored(it)
		found := false
		for _, l := range lines {
			if l == pat {
				found = true
				break
			}
		}
		if !found {
			lines = append(lines, pat)
			changed = true
		}
	}
	if changed {
		if err := writeLines(gi, lines); err != nil {
			return err
		}
	}
	for _, it := range items {
		if st != nil && st.TrackedUnder(it.Rel) {
			if err := git.RmCached(ed.Root, it.Rel); err != nil &&
				!strings.Contains(err.Error(), "did not match any files") {
				return fmt.Errorf("untrack %s: %w", it.Rel, err)
			}
		}
	}
	return nil
}

// Include returns items to the repository: it drops our own anchored patterns
// and appends negations where other rules still exclude the path, then
// re-stages the path so git tracks it again.
func (ed *Editor) Include(st *State, items []Item) error {
	gi := ed.gitignorePath()

	// 1) Drop anchored exclude lines that match our targets exactly.
	targets := make([]Item, 0, len(items)*4)
	for _, it := range items {
		targets = append(targets, ancestors(it.Rel)...)
		targets = append(targets, it)
	}
	lines, err := readLines(gi)
	if err != nil {
		return err
	}
	keep := lines[:0:0]
	removals := make(map[string]bool, len(targets)*2)
	for _, t := range targets {
		removals["/"+escapePath(t.Rel)] = true
		removals["/"+escapePath(t.Rel)+"/"] = true
	}
	removed := false
	for _, l := range lines {
		if removals[l] {
			removed = true
			continue
		}
		keep = append(keep, l)
	}
	if removed {
		if err := writeLines(gi, keep); err != nil {
			return err
		}
	}

	// 2) Re-check what is still excluded after the removals.
	rels := make([]string, 0, len(targets))
	for _, t := range targets {
		rels = append(rels, t.Rel)
	}
	still, err := git.CheckIgnored(ed.Root, rels)
	if err != nil {
		return err
	}

	// 3) Negate the remaining rules in the file that produced them.
	for _, t := range targets {
		m, ok := still[t.Rel]
		if !ok {
			continue
		}
		src := ed.resolveIgnoreFile(m.Source)
		line := "!" + ed.relTo(src, t)
		if err := appendLine(src, line); err != nil {
			return fmt.Errorf("update %s: %w", src, err)
		}
	}

	// 4) Re-stage the requested path (cancels a staged deletion and tracks
	// newly included files). Ignore "nothing to add" style errors.
	for _, it := range items {
		p := filepath.Join(ed.Root, filepath.FromSlash(it.Rel))
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := git.Add(ed.Root, it.Rel); err != nil {
			msg := err.Error()
			if strings.Contains(msg, "did not match any files") ||
				strings.Contains(msg, "ignored by one of your .gitignore") {
				continue
			}
			return fmt.Errorf("add %s: %w", it.Rel, err)
		}
	}
	return nil
}

// resolveIgnoreFile maps a check-ignore source to a writable .gitignore
// inside the repository (falling back to the root .gitignore).
func (ed *Editor) resolveIgnoreFile(source string) string {
	p := source
	if !filepath.IsAbs(p) {
		p = filepath.Join(ed.Root, filepath.FromSlash(source))
	}
	p = filepath.Clean(p)
	if filepath.Base(p) == ".gitignore" {
		if rel, err := filepath.Rel(ed.Root, p); err == nil &&
			!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return p
		}
	}
	return ed.gitignorePath()
}

// relTo renders the negation pattern for target t relative to file src.
func (ed *Editor) relTo(src string, t Item) string {
	rel := t.Rel
	srcDir := filepath.Dir(src)
	if srcDir != ed.Root {
		if r, err := filepath.Rel(srcDir, filepath.Join(ed.Root, filepath.FromSlash(t.Rel))); err == nil {
			rel = filepath.ToSlash(r)
		}
	}
	p := "/" + escapePath(rel)
	if t.IsDir {
		p += "/"
	}
	return p
}
