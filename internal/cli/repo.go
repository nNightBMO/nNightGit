package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nNightBMO/ngit/internal/fsutil"
	"github.com/nNightBMO/ngit/internal/gh"
	git "github.com/nNightBMO/ngit/internal/git"
	"github.com/nNightBMO/ngit/internal/ops"
)

func newInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Initialize a local git repository",
		Long: `Initialize a new git repository with branch "main" and make sure
git has a user identity (derived from your GitHub account when missing).`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			if len(args) > 0 {
				dir = args[0]
			} else {
				dir, _ = os.Getwd()
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				return err
			}
			if git.IsRepo(abs) {
				root, _ := git.Root(abs)
				if fsutil.SamePath(root, abs) {
					return fmt.Errorf("already a git repository: %s", abs)
				}
				return fmt.Errorf("directory is already inside a git repository: %s", root)
			}
			if err := git.Init(abs); err != nil {
				return err
			}
			configured, err := gh.EnsureGitIdentity(abs)
			if err != nil {
				return fmt.Errorf("repository created, but git identity is missing: %w", err)
			}
			fmt.Printf("Initialized git repository in %s (branch main)\n", abs)
			if configured {
				fmt.Println("Configured git identity from your GitHub account.")
			}
			return nil
		},
	}
	return cmd
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show repository status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := git.Root(cwd)
			if err != nil {
				return fmt.Errorf("not inside a git repository")
			}

			branch, _ := git.Branch(root)
			remote, remoteErr := git.RemoteURL(root, "origin")
			ahead, behind, upOK, _ := git.AheadBehind(root)
			lastHash, lastSubject, lastDate := "", "", ""
			if h, s, d, err := git.LastCommit(root); err == nil {
				lastHash, lastSubject, lastDate = h, s, d
			}

			fmt.Printf("Repository: %s\n", root)
			line := "Branch:     " + branch
			if upOK {
				line += " → origin/" + branch
				if ahead > 0 || behind > 0 {
					line += fmt.Sprintf(" (↑%d ↓%d)", ahead, behind)
				}
			} else {
				line += " (no upstream)"
			}
			fmt.Println(line)
			if remoteErr == nil {
				fmt.Printf("Remote:     %s\n", remote)
			} else {
				fmt.Println("Remote:     (none)")
			}
			if lastHash != "" {
				fmt.Printf("Last:       %s %s (%s)\n", lastHash, lastSubject, lastDate)
			} else {
				fmt.Println("Last:       no commits yet")
			}

			changes, err := git.Status(root)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				fmt.Println("\nWorking tree clean.")
				return nil
			}
			var staged, unstaged, untracked []string
			for _, c := range changes {
				label := c.Kind()
				switch {
				case c.Untracked():
					untracked = append(untracked, "?? "+c.Path)
				case c.Staged():
					staged = append(staged, fmt.Sprintf("%c %s", c.X, c.Path))
				default:
					unstaged = append(unstaged, fmt.Sprintf("  %c %s", c.Y, c.Path))
				}
				_ = label
			}
			printGroup("Staged:", staged)
			printGroup("Unstaged:", unstaged)
			printGroup("Untracked:", untracked)
			fmt.Println("\nRun 'ngit update' to commit and push everything above.")
			return nil
		},
	}
}

func printGroup(title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Println("\n" + title)
	for _, l := range lines {
		fmt.Println("  " + l)
	}
}

func newPushCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "push",
		Short: "Push commits to origin",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := git.Root(cwd)
			if err != nil {
				return fmt.Errorf("not inside a git repository")
			}
			return ops.Push(root, func(s string) {
				fmt.Println(s)
			})
		},
	}
}

func newCloneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "clone <owner/repo|repo> [dir]",
		Short: "Clone a GitHub repository",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			repo := args[0]
			if !containsSlash(repo) {
				u, err := gh.Viewer()
				if err != nil {
					return err
				}
				repo = u.Login + "/" + repo
			}
			owner, name, _ := splitRepo(repo)
			destDir := ""
			if len(args) > 1 {
				destDir = args[1]
				abs, err := filepath.Abs(destDir)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(abs, 0o755); err != nil {
					return err
				}
				destDir = abs
			}
			return ops.Clone(destDir, owner, name, func(s string) {
				fmt.Println(s)
			})
		},
	}
}

func containsSlash(s string) bool {
	for _, r := range s {
		if r == '/' {
			return true
		}
	}
	return false
}

func splitRepo(s string) (owner, name string, ok bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			return s[:i], s[i+1:], true
		}
	}
	return "", s, false
}
