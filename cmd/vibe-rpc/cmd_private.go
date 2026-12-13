package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
)

// newPrivateCmd sets how the current repo shows on Discord. `public` is a
// shortcut for `private off`.
func newPrivateCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "private [on|off|name-only|status]",
		Aliases: []string{"public", "privacy"},
		Short:   "Hide this repo on Discord, or show only its name",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			action := "status"
			if cmd.CalledAs() == "public" {
				action = "off"
			} else if len(args) > 0 {
				action = strings.ToLower(args[0])
			}
			switch action {
			case "on", "hidden":
				if err := privacy.AddPrivateCwd(cwd); err != nil {
					return err
				}
				fmt.Printf("%s -> hidden\n", cwd)
			case "off", "public":
				if err := privacy.RemovePrivateCwd(cwd); err != nil {
					return err
				}
				fmt.Printf("%s -> public\n", cwd)
			case "name-only":
				if _, err := privacy.SetCwdVisibility(cwd, "name-only"); err != nil {
					return err
				}
				fmt.Printf("%s -> name-only\n", cwd)
			default:
				res := privacy.Resolve(cwd, config.Load())
				fmt.Printf("%s -> %s (%s)\n", cwd, res.Visibility, res.Reason)
			}
			return nil
		},
	}
}
