package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nNightBMO/ngit/internal/console"
	"github.com/nNightBMO/ngit/internal/git"
	"github.com/nNightBMO/ngit/internal/tui"
)

// Version is injected at build time via -ldflags "-X .../cli.Version=vX.Y.Z".
var Version = "dev"

// Execute runs the CLI and returns an error for a non-zero exit code.
func Execute(version string, args []string) error {
	if version != "" {
		Version = version
	}
	console.Enable()
	root := newRootCmd()
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "ngit: "+err.Error())
		return err
	}
	return nil
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "ngit",
		Short: "nNightGit — manage GitHub repositories from your terminal",
		Long: `nNightGit (ngit) — a CLI and TUI for creating, configuring and
pushing GitHub repositories from the terminal.

Run "ngit" with no arguments to open the TUI.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		Version:       Version,
		RunE: func(cmd *cobra.Command, args []string) error {
			// `ngit` opens the TUI; `ngit <dir>` opens it at a directory.
			opts := tui.Options{Start: tui.StartHome}
			if len(args) > 0 {
				if len(args) > 1 {
					return fmt.Errorf("expected at most one directory, got %d", len(args))
				}
				p, err := filepath.Abs(args[0])
				if err != nil {
					return err
				}
				fi, err := os.Stat(p)
				if err != nil || !fi.IsDir() {
					return fmt.Errorf("unknown command %q (or it is not a directory)", args[0])
				}
				opts.Path = p
				if git.IsRepo(p) {
					if root, err := git.Root(p); err == nil {
						opts.Path = root
					}
				}
			}
			return tui.Run(opts)
		},
	}
	root.SetVersionTemplate("nNightGit {{.Version}}\n")

	root.AddCommand(
		newUpdateCmd(),
		newCreateCmd(),
		newInitCmd(),
		newStatusCmd(),
		newPushCmd(),
		newCloneCmd(),
		newListCmd(),
		newAuthCmd(),
		newSelectCmd(),
		newVersionCmd(),
	)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the nNightGit version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("nNightGit " + Version)
		},
	}
}
