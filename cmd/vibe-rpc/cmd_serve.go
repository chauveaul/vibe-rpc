package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/server"
)

// newServeCmd opens the web dashboard.
func newServeCmd() *cobra.Command {
	return newWebPageCmd("serve", "Open the web dashboard", "/")
}

// newSettingsCmd opens the settings page of the web dashboard.
func newSettingsCmd() *cobra.Command {
	return newWebPageCmd("settings", "Edit your card, agents and privacy in the browser", "/settings")
}

// newWrappedCmd opens the Wrapped story of the web dashboard.
func newWrappedCmd() *cobra.Command {
	return newWebPageCmd("wrapped", "Your stats as a slide-by-slide story", "/wrapped")
}

// newWebPageCmd builds a command that serves the web app and opens route in
// the browser, or just opens it when a dashboard already runs on the port.
func newWebPageCmd(use, short, route string) *cobra.Command {
	var noOpen bool
	var portFlag int
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			p := server.Port()
			if portFlag > 0 {
				p = portFlag
			}
			addr := fmt.Sprintf("127.0.0.1:%d", p)
			u := fmt.Sprintf("http://%s%s", addr, route)
			// A vibe-rpc dashboard is already running there: just open it.
			if server.IsRunningAt(addr) {
				fmt.Printf("vibe-rpc is already serving at %s\n", u)
				if !noOpen {
					openBrowserNow(u)
				}
				return nil
			}
			fmt.Printf("Serving vibe-rpc at %s (Ctrl+C to stop)\n", u)
			if !noOpen {
				openBrowser(u)
			}
			return server.Serve(addr)
		},
	}
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Do not automatically open the browser")
	cmd.Flags().IntVar(&portFlag, "port", 0, "Port to bind on 127.0.0.1 (default 47475)")
	return cmd
}
