package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// newMobileCmd pairs and manages the Android companion app.
func newMobileCmd() *cobra.Command {
	mobileCmd := &cobra.Command{
		Use:   "mobile [pair|status|rotate-token|off]",
		Short: "Pair and manage the Android companion app (direct LAN/Tailscale/USB)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sub := "status"
			if len(args) > 0 {
				sub = strings.ToLower(args[0])
			}
			switch sub {
			case "status":
				cfg := config.Load()
				if !cfg.Mobile.Enabled {
					fmt.Println("Android companion: disabled")
					fmt.Println("Run `vibe-rpc mobile pair` to enable direct PC-to-Android access.")
					return nil
				}
				fmt.Printf("Android companion: enabled on port %d\n", cfg.Mobile.ListenPort())
				if daemon.AlivePID() > 0 {
					fmt.Printf("Daemon: running (pid %d)\n", daemon.AlivePID())
				} else {
					fmt.Println("Daemon: stopped (run `vibe-rpc start`)")
				}
				if ips := server.DetectLANAddresses(); len(ips) > 0 {
					fmt.Printf("Reachable LAN/VPN IPs: %s\n", strings.Join(ips, ", "))
				}
				return nil
			case "pair", "on", "enable":
				portFlag, _ := cmd.Flags().GetInt("port")
				hostFlag, _ := cmd.Flags().GetString("host")
				base := config.Load()
				edited := base.Clone()
				edited.Mobile.Enabled = true
				if portFlag > 0 && portFlag < 65536 {
					edited.Mobile.Port = portFlag
				}
				if edited.Mobile.Token == "" {
					tok, err := config.GenerateMobileToken()
					if err != nil {
						return err
					}
					edited.Mobile.Token = tok
				}
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				daemon.EnsureRunning(true)
				port := edited.Mobile.ListenPort()
				ips := server.DetectLANAddresses()
				host := hostFlag
				if host == "" {
					if len(ips) > 0 {
						host = ips[0]
					} else {
						host = "127.0.0.1"
					}
				}
				pcName, _ := os.Hostname()
				uri := server.MobilePairingURI(host, port, edited.Mobile.Token, pcName)
				fmt.Printf("Android companion enabled (direct PC-only, read-only, token-authenticated).\n\n")
				fmt.Printf("  Host:  %s\n", host)
				fmt.Printf("  Port:  %d\n", port)
				fmt.Printf("  Token: %s\n", edited.Mobile.Token)
				if len(ips) > 1 {
					fmt.Printf("  Other IPs: %s\n", strings.Join(ips[1:], ", "))
				}
				fmt.Printf("\nPairing URI (paste in the Android app):\n  %s\n\n", uri)
				fmt.Printf("Over USB without Wi-Fi:\n  adb reverse tcp:%d tcp:%d  (then use host 127.0.0.1)\n", port, port)
				return nil
			case "rotate-token", "rotate":
				base := config.Load()
				edited := base.Clone()
				tok, err := config.GenerateMobileToken()
				if err != nil {
					return err
				}
				edited.Mobile.Token = tok
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("Rotated Android companion token. Previously paired devices will need to re-pair.")
				fmt.Println("Run `vibe-rpc mobile pair` to view the new pairing details.")
				return nil
			case "off", "disable":
				base := config.Load()
				edited := base.Clone()
				edited.Mobile.Enabled = false
				if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
					return err
				}
				fmt.Println("Android companion disabled. The daemon will stop listening on the LAN.")
				return nil
			default:
				return fmt.Errorf("unknown mobile subcommand %q (expected pair, status, rotate-token, or off)", sub)
			}
		},
	}
	mobileCmd.Flags().Int("port", 0, "Port for the read-only Android companion server (default 47476)")
	mobileCmd.Flags().String("host", "", "Override host/IP in the printed pairing URI (e.g. Tailscale IP)")
	return mobileCmd
}
