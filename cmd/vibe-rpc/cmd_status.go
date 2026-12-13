package main

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/pause"
	"github.com/chauveaul/vibe-rpc/internal/presence"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
)

// newStatusCmd shows the daemon state and the current Discord card; with
// --dump (or as `dump`) it prints the raw state as JSON.
func newStatusCmd() *cobra.Command {
	var dumpFlag bool
	statusCmd := &cobra.Command{
		Use:     "status",
		Aliases: []string{"dump"},
		Short:   "Daemon state and what Discord shows right now",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, agg, st := resolveLiveState()
			discordSt := privacy.Apply(st, cfg)
			vars := format.BuildVars(discordSt, cfg, agg)
			act, cleared := daemon.BuildActivity(discordSt, cfg, agg, &presence.RotationCursor{})
			if dumpFlag || cmd.CalledAs() == "dump" {
				b, _ := json.MarshalIndent(map[string]any{
					"pid":      daemon.AlivePID(),
					"state":    st,
					"activity": act,
					"cleared":  cleared,
					"vars":     vars,
				}, "", "  ")
				fmt.Println(string(b))
				return
			}
			pid := daemon.AlivePID()
			if pid > 0 {
				fmt.Printf("Daemon   : running (pid %d)\n", pid)
			} else {
				fmt.Println("Daemon   : stopped")
			}
			if u := pause.Until(""); !u.IsZero() {
				fmt.Printf("Paused   : until %s\n", u.Format(time.Kitchen))
			}
			fmt.Printf("Agent    : %v (%s)\n", vars["sourcePretty"], st.Status)
			fmt.Printf("Project  : %v\n", vars["project"])
			fmt.Printf("Model    : %v\n", vars["modelPretty"])
			if cleared || act == nil {
				fmt.Println("Discord  : (hidden / paused)")
			} else {
				fmt.Printf("Discord  : [%s] %s | %s\n", act.Name, act.Details, act.State)
			}
		},
	}
	statusCmd.Flags().BoolVar(&dumpFlag, "dump", false, "Dump raw state, variables, and activity as JSON")
	return statusCmd
}
