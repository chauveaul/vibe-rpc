package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/presence"
)

// newPreviewCmd renders the Discord card for every status.
func newPreviewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "preview",
		Short: "Every card, rendered with your config and stats",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			if st.Cwd == "" {
				st.Cwd, _ = os.Getwd()
			}
			if st.CurrentTool == "" {
				st.CurrentTool = "edit_file"
				st.CurrentFile = "main.go"
			}
			for _, s := range config.Statuses {
				cp := st
				cp.Status = s
				act, _ := daemon.BuildActivity(cp, cfg, agg, &presence.RotationCursor{})
				if act != nil {
					fmt.Printf("[%-12s] %s | %s | %s\n", s, act.Name, act.Details, act.State)
				}
			}
		},
	}
}
