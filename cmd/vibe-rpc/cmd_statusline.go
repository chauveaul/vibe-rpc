package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/limits"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// newStatuslineCmd prints a one-line status, as text or waybar JSON.
func newStatuslineCmd() *cobra.Command {
	var slTpl, slFormat string
	var slWatch bool
	statuslineCmd := &cobra.Command{
		Use:   "statusline",
		Short: "One-line status for tmux, prompts, agents and status bars",
		Long: `Prints a one-line status. With --format waybar it prints JSON for a waybar or
noren custom module ("return-type": "json"): text, tooltip, class (attention,
paused, working, thinking, compacting, waiting, shipped, dual, idle, plus the
agent and limit-high / limit-reached), alt (the agent) and percentage (the
fullest usage limit). Text is empty while no agent is active, which hides the
module. Add --watch to keep running and print a line only when it changes.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			switch slFormat {
			case "text", "waybar":
			default:
				return fmt.Errorf("--format must be text or waybar")
			}
			if slWatch && slFormat != "waybar" {
				return fmt.Errorf("--watch needs --format waybar")
			}
			if slFormat == "waybar" {
				return runStatuslineWaybar(slTpl, slWatch)
			}
			// Claude Code pipes its session JSON (incl. rate limits) on stdin.
			if payload := readPipedStdin(300*time.Millisecond, 1<<20); len(payload) > 0 {
				_, _ = limits.SaveFromStatusLine(payload, time.Now())
			}
			cfg, agg, st := resolveLiveState()
			vars := format.BuildVars(st, cfg, agg)
			if slTpl == "" {
				slTpl = "{sourcePretty} · {project} · {modelPretty} · {todayHours} today"
			}
			fmt.Println(format.FillTemplate(slTpl, vars))
			return nil
		},
	}
	statuslineCmd.Flags().StringVar(&slTpl, "template", "", "Template string using {var} placeholders")
	statuslineCmd.Flags().StringVar(&slFormat, "format", "text", "Output format: text, or waybar (JSON for waybar/noren custom modules)")
	statuslineCmd.Flags().BoolVar(&slWatch, "watch", false, "With --format waybar: keep running and print a line whenever the status changes")
	return statuslineCmd
}

// runStatuslineWaybar prints waybar/noren custom-module JSON built from the
// same snapshot VibeNotch gets. With watch it polls once a second and prints
// only when the output changes, so the bar updates live without its own
// interval; it exits quietly when the bar closes the pipe.
func runStatuslineWaybar(tpl string, watch bool) error {
	build := func() ([]byte, error) {
		f := server.BuildNotchFeed()
		text := ""
		if tpl != "" && f.Active {
			cfg, agg, st := resolveLiveState()
			text = format.FillTemplate(tpl, format.BuildVars(st, cfg, agg))
		}
		return json.Marshal(server.BuildWaybar(f, text, time.Now()))
	}
	var last []byte
	for {
		line, err := build()
		if err != nil {
			return err
		}
		if !bytes.Equal(line, last) {
			if _, err := os.Stdout.Write(append(line, '\n')); err != nil {
				return nil
			}
			last = line
		}
		if !watch {
			return nil
		}
		time.Sleep(time.Second)
	}
}
