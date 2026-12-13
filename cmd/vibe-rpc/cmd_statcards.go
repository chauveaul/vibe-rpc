package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/card"
	"github.com/chauveaul/vibe-rpc/internal/privacy"
	"github.com/chauveaul/vibe-rpc/internal/stats"
)

// newStatcardsCmd renders badges, cards and heatmaps as SVG or PNG. Its
// aliases (badge, card, calendar, session-card) pick the kind directly.
func newStatcardsCmd() *cobra.Command {
	var cardMetric, cardOut string
	var cardPNG bool
	var cardScale float64
	statcardsCmd := &cobra.Command{
		Use:     "statcards [badge|card|calendar|session-card]",
		Aliases: []string{"badge", "card", "calendar", "session-card"},
		Short:   "Badges, cards and heatmaps as SVG or PNG",
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := cmd.CalledAs()
			if kind == "statcards" {
				kind = "card"
				if len(args) > 0 {
					kind = args[0]
				}
			}
			agg := loadAggOrScan()
			if cardPNG {
				if cardScale < 1 || cardScale > 4 {
					return fmt.Errorf("--scale must be between 1 and 4")
				}
				var defOut string
				var wPx, hPx int
				switch kind {
				case "card":
					defOut = "vibe-rpc-card.png"
					wPx, hPx = int(card.Width*cardScale), int(card.Height*cardScale)
				case "calendar", "heatmap":
					defOut = "vibe-rpc-heatmap.png"
					wPx, hPx = int(card.HeatmapWidth*cardScale), int(card.HeatmapHeight*cardScale)
				case "session-card":
					defOut = "vibe-rpc-session.png"
					wPx, hPx = int(card.SessionWidth*cardScale), int(card.SessionHeight*cardScale)
				default:
					return fmt.Errorf("--png is supported for card, calendar/heatmap, and session-card")
				}
				out := cardOut
				if out == "" {
					out = defOut
				} else if strings.EqualFold(filepath.Ext(out), ".svg") {
					return fmt.Errorf("--png writes a PNG; use an --out path ending in .png")
				}
				f, err := os.Create(out)
				if err != nil {
					return err
				}
				switch kind {
				case "card":
					err = card.WritePNG(f, card.FromAggregate(agg), cardScale)
				case "calendar", "heatmap":
					err = card.WriteHeatmapPNG(f, agg, time.Now(), cardScale)
				case "session-card":
					cfg, _, st := resolveLiveState()
					st = privacy.Apply(st, cfg)
					err = card.WriteSessionPNG(f, card.SessionFromState(st, time.Now()), cardScale)
				}
				if err != nil {
					f.Close()
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
				abs, _ := filepath.Abs(out)
				fmt.Printf("Wrote %s (%dx%d)\n", abs, wPx, hPx)
				return nil
			}
			var svg string
			switch kind {
			case "badge":
				svg = stats.BadgeSVG(agg, cardMetric)
			case "calendar", "heatmap":
				svg = stats.HeatmapSVG(agg, 91)
			case "session-card":
				cfg, _, st := resolveLiveState()
				st = privacy.Apply(st, cfg)
				svg = stats.SessionCardSVG(st)
			default:
				svg = stats.PosterCardSVG(agg)
			}
			if cardOut != "" {
				return os.WriteFile(cardOut, []byte(svg), 0o644) //nolint:gosec // G306: a file the user asked for, readable like any other
			}
			fmt.Println(svg)
			return nil
		},
	}
	statcardsCmd.Flags().StringVar(&cardMetric, "metric", "hours", "Badge metric: hours|tokens|streak|cost|sessions|lines")
	statcardsCmd.Flags().StringVar(&cardOut, "out", "", "Write to file path (PNG defaults to ./vibe-rpc-card.png)")
	statcardsCmd.Flags().BoolVar(&cardPNG, "png", false, "Render card, calendar/heatmap, or session-card as a shareable PNG")
	statcardsCmd.Flags().Float64Var(&cardScale, "scale", 2, "PNG pixel density (1x–4x, default 2x Retina)")
	return statcardsCmd
}
