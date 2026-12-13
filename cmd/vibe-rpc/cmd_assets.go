package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/server"
)

// newAssetsCmd groups asset commands; `assets export` writes the built-in
// Antigravity status GIFs to a folder.
func newAssetsCmd() *cobra.Command {
	assetsCmd := &cobra.Command{
		Use:   "assets",
		Short: "Save the built-in status GIFs to a folder",
	}
	assetsExportCmd := &cobra.Command{
		Use:   "export [dir]",
		Short: "Write all 7 animated Antigravity GIFs to a folder (default ./agy-discord-gifs)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "agy-discord-gifs"
			if len(args) > 0 {
				dir = args[0]
			}
			written, err := server.ExportGifs(dir)
			if err != nil {
				return err
			}
			for _, p := range written {
				fmt.Printf("  ✓ %s\n", p)
			}
			fmt.Printf("\nUpload these to Discord Developer Portal -> Rich Presence -> Art Assets (keep names like agy-working), or host them over HTTPS and set 'Public GIF Base URL' in `vibe-rpc settings`.\n")
			return nil
		},
	}
	assetsCmd.AddCommand(assetsExportCmd)
	return assetsCmd
}
