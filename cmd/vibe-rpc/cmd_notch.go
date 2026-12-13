package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/paths"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// newNotchCmd turns the VibeNotch companion app on or off, installs it, signs
// it with a stable local identity on macOS, or docks it to a screen edge on
// Linux. On Windows it's a tray icon.
func newNotchCmd() *cobra.Command {
	notchCmd := &cobra.Command{
		Use:   "notch [on|off|install|sign|toggle|jump|move <edge> [offset]]",
		Short: "Live status in the MacBook notch, on a screen edge on Linux, or in the Windows tray",
		Long: `VibeNotch shows live agent status, usage bars and prompts. On macOS it lives
in the MacBook notch. On Linux it docks to a screen edge: drag it to move it,
or use ` + "`vibe-rpc notch move <top|bottom|left|right> [0-1]`" + `. On Windows it's
an icon in the notification area with toast notifications for prompts,
finished turns and usage limits.

On macOS, ` + "`vibe-rpc notch sign`" + ` signs VibeNotch.app with a local certificate
(vibe-rpc-cert, created once in your login keychain) so macOS keeps its
permissions across upgrades. Upgrades are then re-signed automatically.`,
		Args:      cobra.MaximumNArgs(3),
		ValidArgs: []string{"on", "off", "install", "sign", "move"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if !notch.Supported() {
				return fmt.Errorf("VibeNotch runs on macOS, Linux and Windows only")
			}
			if len(args) >= 1 && args[0] == "move" {
				return runNotchMove(args[1:])
			}
			if len(args) > 1 {
				return fmt.Errorf("use `vibe-rpc notch on`, `off`, `install`, `sign` or `move <edge> [offset]`")
			}
			if len(args) == 1 && args[0] == "sign" {
				return runNotchSign(cmd.Context())
			}
			if len(args) == 1 && args[0] == "install" {
				switch runtime.GOOS {
				case "linux":
					return runNotchInstallLinux()
				case "windows":
					fmt.Println("On Windows VibeNotch is a tray icon built into vibe-rpc, so there's nothing to install.")
					fmt.Println("Turn it on with `vibe-rpc notch`.")
					return nil
				}
				if exe, err := os.Executable(); err == nil {
					if app := notch.Bundled(exe); app != "" {
						fmt.Printf("VibeNotch already comes with this install (%s) and updates with it.\n", app)
						fmt.Println("Turn it on with `vibe-rpc notch`.")
						return nil
					}
				}
				ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Minute)
				defer cancel()
				wasRunning := notch.Running()
				if wasRunning {
					notch.Quit()
				}
				fmt.Println("Downloading latest VibeNotch.app from GitHub Releases…")
				res, err := notch.InstallLatest(ctx, notch.InstallOptions{})
				if err != nil {
					return err
				}
				if res.Verified {
					fmt.Println("Checksum verified.")
				}
				fmt.Printf("Installed VibeNotch %s to %s\n", res.Version, res.AppPath)
				keepNotchSigned(cmd.Context(), res.AppPath)
				if wasRunning || config.Load().Notch.Enabled {
					if exe, err := os.Executable(); err == nil {
						if _, err := notch.Launch(install.StableBinaryPath(exe)); err == nil {
							fmt.Println("VibeNotch relaunched. Hover under the notch to open it.")
						}
					}
				} else {
					fmt.Println("Run `vibe-rpc notch` to turn it on.")
				}
				return nil
			}
			on := len(args) == 0 || args[0] == "on"
			if len(args) == 1 && args[0] != "on" && args[0] != "off" {
				return fmt.Errorf("use `vibe-rpc notch on`, `off`, `install`, `sign` or `move <edge> [offset]`")
			}
			if err := setNotchEnabled(on); err != nil {
				return err
			}
			if !on {
				notch.Quit()
				fmt.Println("VibeNotch is off. Turn it back on with `vibe-rpc notch` or in Settings.")
				return nil
			}
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			if runtime.GOOS != "darwin" && notch.Running() {
				// Only one VibeNotch runs per session: restart it, which also
				// picks up a new build.
				notch.Quit()
				for i := 0; i < 20 && notch.Running(); i++ {
					time.Sleep(100 * time.Millisecond)
				}
			}
			if runtime.GOOS == "darwin" {
				keepNotchSigned(cmd.Context(), notch.Find(install.StableBinaryPath(exe)))
			}
			app, err := notch.Launch(install.StableBinaryPath(exe))
			if err != nil {
				return err
			}
			switch runtime.GOOS {
			case "linux":
				fmt.Printf("VibeNotch is on (%s).\n", app)
				fmt.Println("Hover it to open the panel, drag it to any screen edge, or right-click it for options.")
			case "windows":
				fmt.Println("VibeNotch is on: look for its dot in the notification area (it may start under the ^ arrow; drag it onto the taskbar to keep it in view).")
				fmt.Println("Hover it for the status, click it for Pause, Dashboard, Settings and Turn off. Prompts, finished turns and usage limits show as notifications.")
			default:
				fmt.Printf("VibeNotch is on (%s). Hover under the notch to open it.\n", app)
			}
			if install.ClaudeStatusLineState("") != "vibe-rpc" || install.AgyStatusLineState("") != "vibe-rpc" {
				fmt.Println("Tip: for real 5-hour & weekly usage bars, turn on Claude Code / Antigravity usage limits in `vibe-rpc settings`.")
			}
			return nil
		},
	}
	notchCmd.AddCommand(newNotchControlCmds()...)
	return notchCmd
}

// newNotchFeedCmd streams the live status the VibeNotch app reads.
func newNotchFeedCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "notch-feed",
		Short:  "Stream live status as JSON lines for the VibeNotch app",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			enc := json.NewEncoder(os.Stdout)
			for {
				// A failed write means the notch app went away: exit quietly.
				if err := enc.Encode(server.BuildNotchFeed()); err != nil {
					return nil
				}
				time.Sleep(time.Second)
			}
		},
	}
}

// setNotchEnabled persists notch.enabled without freezing other defaults.
func setNotchEnabled(on bool) error {
	base := config.Load()
	edited := base.Clone()
	edited.Notch.Enabled = on
	_, err := config.SaveDiff(paths.ConfigPath(), base, edited)
	return err
}

// runNotchMove docks the Linux VibeNotch to an edge: `notch move left 0.3`.
// The running app picks the change up within a second.
func runNotchMove(args []string) error {
	if len(args) == 0 || !config.ValidNotchEdge(args[0]) {
		return fmt.Errorf("use `vibe-rpc notch move <top|bottom|left|right> [offset]`, where offset runs from 0 to 1 (0.5 is the middle)")
	}
	offset := 0.5
	if len(args) == 2 {
		v, err := strconv.ParseFloat(args[1], 64)
		if err != nil || v < 0 || v > 1 {
			return fmt.Errorf("offset must be a number from 0 to 1 (0.5 is the middle of the edge)")
		}
		offset = v
	}
	base := config.Load()
	edited := base.Clone()
	edited.Notch.Edge = args[0]
	edited.Notch.Offset = &offset
	if _, err := config.SaveDiff(paths.ConfigPath(), base, edited); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		fmt.Println("Saved. On macOS VibeNotch always sits in the notch; the edge applies on Linux.")
		return nil
	case "windows":
		fmt.Println("Saved. On Windows VibeNotch lives in the notification area; the edge applies on Linux.")
		return nil
	}
	fmt.Printf("VibeNotch moved to the %s edge (%.0f%% along).\n", args[0], offset*100)
	return nil
}

// runNotchInstallLinux writes the app embedded in this binary to disk and
// checks its Python and GTK dependencies.
func runNotchInstallLinux() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = install.StableBinaryPath(exe)
	app, problem, err := notch.InstallLinux(exe)
	if err != nil {
		return err
	}
	fmt.Printf("VibeNotch is ready at %s (it comes with vibe-rpc and updates with it).\n", app)
	if problem != "" {
		return errors.New(problem)
	}
	fmt.Println("Dependencies found. Turn it on with `vibe-rpc notch`.")
	return nil
}

// runNotchSign is `vibe-rpc notch sign`: it signs the installed VibeNotch.app
// with vibe-rpc-cert, creating that certificate in the login keychain the
// first time, so macOS keeps VibeNotch's permissions across upgrades.
func runNotchSign(ctx context.Context) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("signing is only needed on macOS; VibeNotch on Linux and Windows keeps its settings across upgrades")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = install.StableBinaryPath(exe)
	app := notch.Find(exe)
	if app == "" {
		return notch.ErrNotInstalled
	}
	s := notch.Signer{Out: os.Stdout}
	// Re-signing rewrites the app on disk, so stop a running copy first and
	// bring it back afterwards.
	wasRunning := notch.Running() && s.Authority(ctx, app) != notch.CertName
	if wasRunning {
		notch.Quit()
	}
	res, err := s.SignApp(ctx, app)
	if wasRunning {
		defer func() {
			if _, err := notch.Launch(exe); err == nil {
				fmt.Println("VibeNotch relaunched.")
			}
		}()
	}
	if errors.Is(err, notch.ErrDeveloperID) {
		fmt.Printf("%s is signed by %s, which already keeps its permissions across upgrades. Nothing to do.\n", app, res.Before)
		return nil
	}
	if err != nil {
		return err
	}
	if !res.Changed {
		fmt.Printf("%s is already signed with %q. Nothing to do: macOS keeps its permissions.\n", app, notch.CertName)
		return nil
	}
	fmt.Printf("Signed %s with %q.\n", app, notch.CertName)
	fmt.Println("The signature changed, so macOS may ask for VibeNotch's permissions one last time.")
	fmt.Printf("From now on vibe-rpc re-signs new versions with %q before launching them, so they stick.\n", notch.CertName)
	return nil
}

// keepNotchSigned re-signs a freshly installed or upgraded VibeNotch.app with
// vibe-rpc-cert when the user has set that up with `vibe-rpc notch sign`. It
// never creates the certificate, and a failure only costs the stable
// identity, so it warns instead of failing the command.
func keepNotchSigned(ctx context.Context, app string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	signed, err := notch.Signer{}.KeepSigned(ctx, app)
	switch {
	case err != nil:
		fmt.Printf("Couldn't re-sign VibeNotch with %q: %v\n", notch.CertName, err)
		fmt.Println("macOS may ask for its permissions again; run `vibe-rpc notch sign` to retry.")
	case signed:
		fmt.Printf("Signed VibeNotch with %q, so macOS keeps its permissions.\n", notch.CertName)
	}
}
