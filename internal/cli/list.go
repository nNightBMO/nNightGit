package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nNightBMO/ngit/internal/gh"
	gitpkg "github.com/nNightBMO/ngit/internal/git"
	"github.com/nNightBMO/ngit/internal/textutil"
	"github.com/nNightBMO/ngit/internal/tui"
)

func newListCmd() *cobra.Command {
	var (
		search string
		limit  int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List your GitHub repositories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			repos, err := gh.ListRepos(limit)
			if err != nil {
				return err
			}
			q := strings.ToLower(strings.TrimSpace(search))
			filtered := repos[:0]
			for _, r := range repos {
				if q == "" ||
					strings.Contains(strings.ToLower(r.Name), q) ||
					strings.Contains(strings.ToLower(r.Description), q) ||
					strings.Contains(strings.ToLower(r.FullName()), q) {
					filtered = append(filtered, r)
				}
			}
			if len(filtered) == 0 {
				fmt.Println("No repositories found.")
				return nil
			}
			nameW := 4
			for _, r := range filtered {
				if n := len(r.Name); n > nameW && n < 28 {
					nameW = n
				}
			}
			fmt.Printf("%s  %-9s  %-9s  %-11s  %s\n",
				textutil.PadRight("NAME", nameW), "VISIBILITY", "LANG", "PUSHED", "URL")
			for _, r := range filtered {
				lang := r.Language
				if lang == "" {
					lang = "-"
				}
				fmt.Printf("%s  %-9s  %-9s  %-11s  %s\n",
					textutil.PadRight(r.Name, nameW),
					strings.ToLower(r.Visibility),
					textutil.Truncate(lang, 9),
					textutil.Truncate(textutil.RelTime(r.PushedAt), 11),
					r.URL)
			}
			fmt.Printf("\n%d repositories. Run 'ngit' for interactive management.\n", len(filtered))
			return nil
		},
	}
	cmd.Flags().StringVarP(&search, "search", "s", "", "filter by name, owner or description (case-insensitive)")
	cmd.Flags().IntVar(&limit, "limit", 100, "maximum number of repositories")
	return cmd
}

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Check GitHub CLI authentication",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			u, err := gh.Viewer()
			if err != nil {
				return err
			}
			name := u.Name
			if name == "" {
				name = u.Login
			}
			fmt.Printf("Logged in as %s (@%s)\n", name, u.Login)
			return nil
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "login",
		Short: "Log in to GitHub interactively",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := gh.LoginInteractive(); err != nil {
				return err
			}
			u, err := gh.Viewer()
			if err != nil {
				return err
			}
			fmt.Printf("Logged in as @%s\n", u.Login)
			return nil
		},
	})
	return cmd
}

func newSelectCmd() *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "select",
		Short: "Open the TUI on the repository file selector",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := path
			if dir == "" {
				dir, _ = os.Getwd()
			}
			cwd := dir
			root, err := rootOf(cwd)
			if err != nil {
				return err
			}
			return tui.Run(tui.Options{Start: tui.StartFiles, Path: root})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "repository directory (default: current)")
	return cmd
}

func rootOf(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return gitpkg.Root(abs)
}
