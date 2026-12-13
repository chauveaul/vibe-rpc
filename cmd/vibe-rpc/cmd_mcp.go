package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/mcp"
	"github.com/chauveaul/vibe-rpc/internal/paths"
)

// newMcpCmd serves stats over MCP on stdio, or registers/unregisters the
// server with Antigravity.
func newMcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp [install|uninstall]",
		Short: "Let an agent query your stats over MCP",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				switch args[0] {
				case "install":
					if err := mcp.InstallConfig("", install.ResolveBinary()); err != nil {
						return err
					}
					fmt.Printf("Registered vibe-rpc MCP server in %s\n", paths.AgyMcpConfigPath())
					return nil
				case "uninstall":
					ok, err := mcp.UninstallConfig("")
					if err != nil {
						return err
					}
					if ok {
						fmt.Printf("Removed vibe-rpc MCP server from %s\n", paths.AgyMcpConfigPath())
					} else {
						fmt.Println("vibe-rpc MCP server was not registered.")
					}
					return nil
				}
			}
			return mcp.ServeStdio(os.Stdin, os.Stdout)
		},
	}
}
