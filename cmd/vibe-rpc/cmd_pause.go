package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/pause"
)

// newPauseCmd hides the Discord status for a while. `resume` and `unpause`
// end a pause.
func newPauseCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "pause [duration|off|status]",
		Aliases: []string{"resume", "unpause"},
		Short:   "Hide your Discord status for a while",
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.CalledAs() == "resume" || cmd.CalledAs() == "unpause" {
				pause.Clear("")
				fmt.Println("Discord presence resumed.")
				return nil
			}
			arg := ""
			if len(args) > 0 {
				arg = strings.ToLower(args[0])
			}
			switch arg {
			case "off", "clear", "resume":
				pause.Clear("")
				fmt.Println("Discord presence resumed.")
			case "status":
				if u := pause.Until(""); u.IsZero() {
					fmt.Println("Not paused.")
				} else {
					fmt.Printf("Paused until %s (%s remaining)\n", u.Format(time.Kitchen), time.Until(u).Round(time.Second))
				}
			default:
				dur, ok := pause.ParseDuration(arg)
				if !ok {
					return fmt.Errorf("invalid duration %q (use e.g. 30m, 2h, 1h30m)", arg)
				}
				until, err := pause.Set(dur, "")
				if err != nil {
					return err
				}
				fmt.Printf("Discord presence paused until %s\n", until.Format(time.Kitchen))
			}
			return nil
		},
	}
}
