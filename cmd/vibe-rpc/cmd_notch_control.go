package main

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/notch"
)

// newNotchControlCmds are `vibe-rpc notch toggle` and `vibe-rpc notch jump`:
// actions for a hotkey. vibe-rpc never grabs keys itself; bind these in
// makiwm, skhd or Raycast instead.
func newNotchControlCmds() []*cobra.Command {
	mk := func(action, short, long string) *cobra.Command {
		return &cobra.Command{
			Use:   action,
			Short: short,
			Long:  long + "\n\nBind it to a key in makiwm, skhd or Raycast, e.g. in makiwm's config.kdl\n(use the full path: makiwm starts commands with a minimal PATH):\n\n    binds {\n        Mod+N { spawn \"/opt/homebrew/bin/vibe-rpc\" \"notch\" \"" + action + "\"; }\n    }",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return runNotchControl(action)
			},
		}
	}
	return []*cobra.Command{
		mk("toggle", "Open or close the VibeNotch panel (for a hotkey)",
			"Opens the VibeNotch panel, or closes it when it's open."),
		mk("jump", "Focus the agent that has waited longest (for a hotkey)",
			"Focuses the window of the agent that has waited longest for a permission\nor an answer, exactly like clicking its alert in VibeNotch."),
	}
}

// notchProcessRunning is notch.Running, swapped out in tests (the machine
// running them may have a real VibeNotch open).
var notchProcessRunning = notch.Running

// runNotchControl forwards an action to the running VibeNotch.
func runNotchControl(action string) error {
	if !notch.Supported() {
		return fmt.Errorf("VibeNotch runs on macOS, Linux and Windows only")
	}
	if runtime.GOOS == "windows" {
		return fmt.Errorf("`vibe-rpc notch %s` works with VibeNotch on macOS; the Windows tray has no panel to drive", action)
	}
	reply, err := notch.Control(action)
	if errors.Is(err, notch.ErrNotRunning) && notchProcessRunning() {
		// Running, but not listening: a VibeNotch without hotkey actions.
		if runtime.GOOS == "linux" {
			return fmt.Errorf("the Linux VibeNotch doesn't take hotkey actions yet")
		}
		return fmt.Errorf("this VibeNotch is too old for hotkey actions; update it with `vibe-rpc notch install` (or `vibe-rpc upgrade`)")
	}
	if err != nil {
		return err
	}
	if !reply.OK {
		if reply.Error == "" {
			reply.Error = "VibeNotch couldn't do that"
		}
		return errors.New(reply.Error)
	}
	if reply.Message != "" {
		fmt.Println(reply.Message)
	}
	return nil
}
