package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/readmesync"
)

// newReadmeSyncCmd pushes rendered PNG cards to an orphan GitHub branch for
// profile READMEs.
func newReadmeSyncCmd() *cobra.Command {
	var rsRemote, rsBranch string
	var rsCards []string
	var rsInterval int
	var rsScale float64
	var rsForce, rsDryRun bool
	readmeSyncCmd := &cobra.Command{
		Use:   "readme-sync [setup <owner/repo|url>|status|off]",
		Short: "Auto-sync activity heatmap to a GitHub README branch",
		Args:  cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			sub := "sync"
			if len(args) > 0 {
				sub = strings.ToLower(args[0])
			}
			switch sub {
			case "setup", "on", "enable":
				remote := rsRemote
				if len(args) > 1 && remote == "" {
					remote = args[1]
				}
				base := config.Load()
				if remote == "" {
					remote = base.ReadmeSync.Remote
				}
				if strings.TrimSpace(remote) == "" {
					return fmt.Errorf("missing target repository (e.g. `vibe-rpc readme-sync setup owner/repo`)")
				}
				edited := base.Clone()
				edited.ReadmeSync.Enabled = true
				edited.ReadmeSync.Remote = strings.TrimSpace(remote)
				if rsBranch != "" {
					edited.ReadmeSync.Branch = strings.TrimSpace(rsBranch)
				}
				if rsInterval > 0 {
					edited.ReadmeSync.IntervalMin = rsInterval
				}
				if rsScale > 0 {
					edited.ReadmeSync.Scale = rsScale
				}
				if len(rsCards) > 0 {
					edited.ReadmeSync.Cards = rsCards
				}
				saved, err := config.SaveDiff(paths.ConfigPath(), base, edited)
				if err != nil {
					return err
				}
				fmt.Printf("README sync enabled -> %s (branch %s, every %dm)\n",
					saved.ReadmeSync.Remote, saved.ReadmeSync.EffectiveBranch(), saved.ReadmeSync.EffectiveIntervalMin())
				agg := loadAggOrScan()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				res, err := readmesync.Sync(ctx, agg, saved.ReadmeSync, readmesync.Options{Force: rsForce, DryRun: rsDryRun})
				if err != nil {
					return err
				}
				if res.DryRun {
					fmt.Printf("Dry run: rendered %s (%d B) for %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				} else if res.Skipped {
					fmt.Printf("Already up to date (%s on %s).\n", strings.Join(res.Files, ", "), res.Branch)
				} else {
					fmt.Printf("Pushed %s (%d B) to %s@%s.\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				}
				for _, f := range res.Files {
					if u := saved.ReadmeSync.RawURL(f); u != "" {
						fmt.Printf("\nEmbed in README.md:\n  <img src=\"%s\" alt=\"Coding activity via vibe-rpc\" width=\"100%%\">\n", u)
					}
				}
				return nil
			case "status":
				cfg := config.Load().ReadmeSync
				st := readmesync.LoadState("")
				stateLabel := "off"
				if cfg.Enabled {
					stateLabel = "on"
				}
				fmt.Printf("README sync : %s\n", stateLabel)
				if cfg.Remote != "" {
					fmt.Printf("Remote      : %s (%s)\n", cfg.Remote, cfg.ResolveRemote())
				}
				fmt.Printf("Branch      : %s\n", cfg.EffectiveBranch())
				fmt.Printf("Interval    : %dm\n", cfg.EffectiveIntervalMin())
				fmt.Printf("Cards       : %s (scale %.0fx)\n", strings.Join(cfg.EffectiveCards(), ", "), cfg.EffectiveScale())
				if !st.LastPushedAt.IsZero() {
					fmt.Printf("Last pushed : %s (%s)\n", st.LastPushedAt.Local().Format("2006-01-02 15:04:05"), strings.Join(st.LastFiles, ", "))
				}
				if st.LastError != "" {
					fmt.Printf("Last error  : %s\n", st.LastError)
				}
				for _, c := range cfg.EffectiveCards() {
					if fn, err := readmesync.CardFilename(c); err == nil {
						if u := cfg.RawURL(fn); u != "" {
							fmt.Printf("URL         : %s\n", u)
						}
					}
				}
				return nil
			case "off", "disable":
				base := config.Load()
				edited := base.Clone()
				edited.ReadmeSync.Enabled = false
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("README sync disabled.")
				return nil
			case "sync", "push", "now":
				cfg := config.Load().ReadmeSync
				if rsRemote != "" {
					cfg.Remote = rsRemote
				}
				if rsBranch != "" {
					cfg.Branch = rsBranch
				}
				if rsScale > 0 {
					cfg.Scale = rsScale
				}
				if len(rsCards) > 0 {
					cfg.Cards = rsCards
				}
				agg := loadAggOrScan()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				res, err := readmesync.Sync(ctx, agg, cfg, readmesync.Options{Force: rsForce, DryRun: rsDryRun})
				if err != nil {
					return err
				}
				if res.DryRun {
					fmt.Printf("Dry run: rendered %s (%d B) for %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				} else if res.Skipped {
					fmt.Printf("Unchanged — skipped push (%s on %s). Pass --force to push anyway.\n", strings.Join(res.Files, ", "), res.Branch)
				} else {
					fmt.Printf("Pushed %s (%d B) -> %s@%s\n", strings.Join(res.Files, ", "), res.Bytes, res.Remote, res.Branch)
				}
				return nil
			default:
				return fmt.Errorf("unknown readme-sync subcommand %q (expected setup, status, off, or no argument to sync now)", sub)
			}
		},
	}
	readmeSyncCmd.Flags().StringVar(&rsRemote, "remote", "", "Target repo (owner/repo or git URL)")
	readmeSyncCmd.Flags().StringVar(&rsBranch, "branch", "", "Orphan branch to push to (default vibe-rpc-stats)")
	readmeSyncCmd.Flags().IntVar(&rsInterval, "interval", 0, "Auto-sync interval in minutes (default 60, min 5)")
	readmeSyncCmd.Flags().Float64Var(&rsScale, "scale", 0, "PNG scale factor 1..4 (default 2)")
	readmeSyncCmd.Flags().StringSliceVar(&rsCards, "cards", nil, "Cards to sync (activity, card)")
	readmeSyncCmd.Flags().BoolVar(&rsForce, "force", false, "Push even if the rendered image is unchanged")
	readmeSyncCmd.Flags().BoolVar(&rsDryRun, "dry-run", false, "Render without pushing")
	return readmeSyncCmd
}
