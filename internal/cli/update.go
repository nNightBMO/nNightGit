package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	git "github.com/nNightBMO/ngit/internal/git"
	"github.com/nNightBMO/ngit/internal/ops"
)

func newUpdateCmd() *cobra.Command {
	var message string
	var noPush bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Stage, commit and push all repository files",
		Long: `Stage everything that belongs to the repository (per .gitignore),
commit it and push to the remote. With nothing to commit or push the
relevant step is skipped quietly.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := git.Root(cwd)
			if err != nil {
				return errors.New("not inside a git repository (run 'ngit init' or 'ngit create' first)")
			}
			return ops.Update(root, message, noPush, func(s string) {
				fmt.Println(s)
			})
		},
	}
	cmd.Flags().StringVarP(&message, "message", "m", "", "commit message (default: timestamped)")
	cmd.Flags().BoolVar(&noPush, "no-push", false, "commit only, do not push")
	return cmd
}
