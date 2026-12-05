// Package fsutil provides filesystem scanning helpers.
package fsutil

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// SamePath reports whether two paths refer to the same filesystem location.
// On Windows paths are case-insensitive and may use either separator, so the
// comparison folds case after normalization; elsewhere it is exact.
func SamePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Entry is a repository-relative filesystem entry.
type Entry struct {
	Rel   string // slash-separated path relative to the scan root
	IsDir bool
	Size  int64
}

// MaxScanEntries caps a single scan to keep the TUI responsive.
const MaxScanEntries = 50000

// Scan walks root and returns all entries except those inside .git directories.
// Hidden files are included. The result is sorted by path.
func Scan(root string) ([]Entry, error) {
	var out []Entry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// Unreadable entries are skipped rather than aborting the scan.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			out = append(out, Entry{Rel: rel, IsDir: true})
			if len(out) >= MaxScanEntries {
				return fs.SkipAll
			}
			return nil
		}
		size := int64(-1)
		if info, ierr := d.Info(); ierr == nil {
			size = info.Size()
		}
		out = append(out, Entry{Rel: rel, Size: size})
		if len(out) >= MaxScanEntries {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, nil
}

// FindRoot walks up from dir looking for a directory named name.
func FindRoot(dir, name string) string {
	cur, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		p := filepath.Join(cur, name)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

// HasReadme reports whether dir contains a README file (any case/extension).
func HasReadme(dir string) bool {
	return hasFile(dir, "readme")
}

// HasGitignore reports whether dir contains a .gitignore.
func HasGitignore(dir string) bool {
	return hasFile(dir, ".gitignore")
}

// HasLicense reports whether dir contains a LICENSE/COPYING file.
func HasLicense(dir string) bool {
	return hasFile(dir, "license") || hasFile(dir, "copying")
}

func hasFile(dir, base string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if name == base || strings.HasPrefix(name, base+".") ||
			strings.HasPrefix(name, base+"-") {
			return true
		}
	}
	return false
}

// HumanSize formats a byte count compactly.
func HumanSize(n int64) string {
	switch {
	case n < 0:
		return "?"
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
	}
}
