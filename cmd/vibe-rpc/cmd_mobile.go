package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/daemon"
	"github.com/chauveaul/vibe-rpc/internal/mobiletls"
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
				id, idErr := mobiletls.Load()
				if idErr != nil {
					fmt.Println("Not listening: the phone has to pair again over an encrypted connection.")
					fmt.Println("Update the Android app, then run `vibe-rpc mobile pair`.")
				} else {
					fmt.Println("Encryption: TLS, pinned to this computer's certificate")
					fmt.Printf("Certificate fingerprint (SHA-256): %s\n", id.Fingerprint)
				}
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
				p, err := pairMobile(portFlag)
				if err != nil {
					return err
				}
				daemon.EnsureRunning(true)
				port := p.cfg.ListenPort()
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
				uri := server.MobilePairingURI(host, port, p.cfg.Token, p.id.Fingerprint, pcName)
				fmt.Printf("Android companion enabled (direct PC-only, read-only, encrypted, token-authenticated).\n\n")
				if p.revoked {
					fmt.Printf("Phones paired before this need to pair again: their connection wasn't encrypted, so the\nold token was replaced. Update the Android app on them first.\n\n")
				}
				fmt.Printf("  Host:  %s\n", host)
				fmt.Printf("  Port:  %d\n", port)
				fmt.Printf("  Token: %s\n", p.cfg.Token)
				fmt.Printf("  Certificate fingerprint (SHA-256):\n         %s\n", p.id.Fingerprint)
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
				if _, err := mobiletls.Create(); err != nil {
					return err
				}
				fmt.Println("Rotated Android companion token and certificate. Previously paired devices will need to re-pair.")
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

// mobilePairing is what `vibe-rpc mobile pair` hands to the phone.
type mobilePairing struct {
	cfg config.MobileConfig
	id  mobiletls.Identity
	// revoked: an earlier token was replaced, so paired phones must pair again.
	revoked bool
}

// pairMobile turns the mobile listener on and makes the token and certificate
// it needs, keeping the ones already there so a second phone can pair too.
//
// A token without a usable certificate dates from when the connection was plain
// HTTP. Anyone on the network could have read it, so it is replaced.
func pairMobile(port int) (mobilePairing, error) {
	id, err := mobiletls.Load()
	fresh := mobiletls.NeedsNew(err)
	if err != nil && !fresh {
		return mobilePairing{}, err
	}
	base := config.Load()
	edited := base.Clone()
	edited.Mobile.Enabled = true
	if port > 0 && port < 65536 {
		edited.Mobile.Port = port
	}
	revoked := fresh && base.Mobile.Token != ""
	if edited.Mobile.Token == "" || fresh {
		tok, err := config.GenerateMobileToken()
		if err != nil {
			return mobilePairing{}, err
		}
		edited.Mobile.Token = tok
	}
	if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
		return mobilePairing{}, err
	}
	// Only once the new token is saved: with a certificate in place, the old
	// one would look safe to keep.
	if fresh {
		if id, err = mobiletls.Create(); err != nil {
			return mobilePairing{}, err
		}
	}
	return mobilePairing{cfg: edited.Mobile, id: id, revoked: revoked}, nil
}
