package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/nNightBMO/ngit/internal/config"
	"github.com/nNightBMO/ngit/internal/ops"
)

func newCreateCmd() *cobra.Command {
	var (
		path        string
		description string
		license     string
		gitignore   string
	)
	cmd := &cobra.Command{
		Use:   "create [name]",
		Short: "Create a local and GitHub repository",
		Long: `Create a git repository in a directory (default: current one),
optionally scaffold README/.gitignore/LICENSE, then create the GitHub
repository with the chosen visibility and push the project.

Defaults for visibility, description, license, gitignore, readme and
push come from ~/.config/ngit/config.json.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _ := config.Load()

			dir := path
			if dir == "" {
				dir, _ = os.Getwd()
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}

			name := ""
			if len(args) > 0 {
				name = args[0]
			} else {
				name = filepath.Base(abs)
			}
			if name == "" || name == "." || name == "/" ||
				name == string(filepath.Separator) || filepath.VolumeName(name) != "" {
				return errors.New("cannot derive a repository name from this path — pass one explicitly")
			}

			// Flags whose defaults come from the config.
			readme := cfg.Defaults.ReadmeOn()
			if f := cmd.Flags().Lookup("readme"); f != nil && f.Changed {
				readme, _ = cmd.Flags().GetBool("readme")
			}
			push := cfg.Defaults.PushOn()
			if f := cmd.Flags().Lookup("push"); f != nil && f.Changed {
				push, _ = cmd.Flags().GetBool("push")
			}
			if f := cmd.Flags().Lookup("description"); f != nil && !f.Changed {
				description = cfg.Defaults.Description
			}
			if f := cmd.Flags().Lookup("license"); f != nil && !f.Changed {
				license = cfg.Defaults.License
			}
			if f := cmd.Flags().Lookup("gitignore"); f != nil && !f.Changed {
				gitignore = cfg.Defaults.Gitignore
			}
			visibility := cfg.Defaults.Visibility
			if visibility == "" {
				visibility = "private"
			}
			visSet := ""
			for _, v := range []string{"private", "public", "internal"} {
				if f := cmd.Flags().Lookup(v); f != nil && f.Changed {
					if visSet != "" {
						return errors.New("use only one of --private, --public, --internal")
					}
					visSet = v
				}
			}
			if visSet != "" {
				visibility = visSet
			}

			return ops.Create(ops.CreateOptions{
				Dir:         abs,
				Name:        name,
				Visibility:  visibility,
				Description: description,
				License:     license,
				Gitignore:   gitignore,
				Readme:      readme,
				Push:        push,
			}, func(s string) {
				fmt.Println(s)
			})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "local directory (default: current directory)")
	cmd.Flags().StringVarP(&description, "description", "d", "", "repository description")
	cmd.Flags().StringVarP(&license, "license", "l", "", "SPDX license key, e.g. MIT")
	cmd.Flags().StringVarP(&gitignore, "gitignore", "g", "", "gitignore template, e.g. Go or Python")
	cmd.Flags().Bool("private", false, "create a private repository")
	cmd.Flags().Bool("public", false, "create a public repository")
	cmd.Flags().Bool("internal", false, "create an internal repository (organizations)")
	cmd.Flags().Bool("readme", true, "create README.md when missing")
	cmd.Flags().Bool("push", true, "push to GitHub after creating")
	return cmd
}
