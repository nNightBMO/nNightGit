package ignore

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeGitignore(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readGitignore(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// Windows checkouts may contain CRLF line endings; every pattern must be read
// back without a trailing carriage return so exact-match comparisons work.
func TestReadLinesCRLF(t *testing.T) {
	dir := t.TempDir()
	writeGitignore(t, dir, "/build/\r\n*.log\r\n")

	lines, err := readLines(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/build/", "*.log"}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines %q, want %d", len(lines), lines, len(want))
	}
	for i, l := range lines {
		if l != want[i] {
			t.Errorf("line %d = %q, want %q", i, l, want[i])
		}
	}
}

// Excluding into a CRLF file must not duplicate an existing pattern (the
// exact-match check has to ignore the carriage return), and an untouched
// file keeps its original line endings.
func TestExcludeCRLFNoDuplicate(t *testing.T) {
	dir := t.TempDir()
	writeGitignore(t, dir, "/secret/\r\n")
	ed := &Editor{Root: dir}

	// st == nil skips the git index part; this test only covers the file.
	if err := ed.Exclude(nil, []Item{{Rel: "secret", IsDir: true}}); err != nil {
		t.Fatal(err)
	}
	if got := readGitignore(t, dir); got != "/secret/\r\n" {
		t.Errorf(".gitignore changed unexpectedly: %q", got)
	}

	// A new pattern is appended once, and the file stays readable.
	if err := ed.Exclude(nil, []Item{{Rel: "build", IsDir: true}}); err != nil {
		t.Fatal(err)
	}
	lines, err := readLines(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "/secret/" || lines[1] != "/build/" {
		t.Errorf("lines = %q, want [/secret/ /build/]", lines)
	}
}

// Exclude patterns must always be slash-separated and anchored at the root,
// regardless of the OS path separator, because .gitignore is OS-independent.
func TestAnchoredUsesSlashes(t *testing.T) {
	cases := []struct {
		item Item
		want string
	}{
		{Item{Rel: "a/b.txt", IsDir: false}, "/a/b.txt"},
		{Item{Rel: "a/b", IsDir: true}, "/a/b/"},
		{Item{Rel: "file with spaces.md", IsDir: false}, "/file with spaces.md"},
		{Item{Rel: "weird[1].log", IsDir: false}, `/weird\[1\].log`},
	}
	for _, c := range cases {
		if got := anchored(c.item); got != c.want {
			t.Errorf("anchored(%+v) = %q, want %q", c.item, got, c.want)
		}
	}
}

// Full exclude/include round trip on a real repository whose .gitignore uses
// CRLF line endings — the Windows default with core.autocrlf.
func TestExcludeIncludeRoundtripCRLF(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "config", "user.name", "ngit-test")
	gitRun(t, dir, "config", "user.email", "ngit-test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("k\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drop.txt"), []byte("d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeGitignore(t, dir, "/drop.txt\r\n")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "init")

	ed := &Editor{Root: dir}
	st := &State{
		Root:    dir,
		Tracked: map[string]bool{"keep.txt": true, "drop.txt": true},
	}

	// Exclude an already-ignored file: no duplicate pattern, file untouched.
	if err := ed.Exclude(st, []Item{{Rel: "drop.txt"}}); err != nil {
		t.Fatal(err)
	}
	if got := readGitignore(t, dir); got != "/drop.txt\r\n" {
		t.Errorf(".gitignore = %q, want %q", got, "/drop.txt\r\n")
	}

	// Exclude a tracked file: pattern appended, file untracked.
	if err := ed.Exclude(st, []Item{{Rel: "keep.txt"}}); err != nil {
		t.Fatal(err)
	}
	lines, err := readLines(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "/drop.txt" || lines[1] != "/keep.txt" {
		t.Fatalf("lines = %q, want [/drop.txt /keep.txt]", lines)
	}
	if out, err := exec.Command("git", "-C", dir, "ls-files").Output(); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(out), "keep.txt") {
		t.Errorf("keep.txt still tracked: %q", out)
	}

	// Include it back: pattern removed, file tracked again.
	st.Tracked = map[string]bool{"drop.txt": true}
	if err := ed.Include(st, []Item{{Rel: "keep.txt"}}); err != nil {
		t.Fatal(err)
	}
	lines, err = readLines(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0] != "/drop.txt" {
		t.Errorf("after include, lines = %q, want [/drop.txt]", lines)
	}
	if out, err := exec.Command("git", "-C", dir, "ls-files").Output(); err != nil {
		t.Fatal(err)
	} else if !strings.Contains(string(out), "keep.txt") {
		t.Errorf("keep.txt not tracked after include: %q", out)
	}
}
