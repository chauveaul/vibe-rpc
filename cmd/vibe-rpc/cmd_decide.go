package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/chauveaul/vibe-rpc/internal/decide"
)

// newDecideCmd answers a permission prompt that an agent's hook is holding
// open for VibeNotch. VibeNotch runs it for its Allow once / Deny buttons, so
// the socket, the peer-UID check and the id rules live in one Go
// implementation (internal/decide) instead of being repeated in Swift.
func newDecideCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "decide <request-id> allow|deny",
		Short:  "Answer a permission prompt waiting for VibeNotch",
		Hidden: true,
		Args:   cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, ok := decide.ParseDecision(args[1])
			if !ok {
				return fmt.Errorf("decision must be allow or deny, not %q", args[1])
			}
			if err := decide.Send(args[0], d); err != nil {
				if errors.Is(err, decide.ErrExpired) {
					return errors.New("that prompt isn't waiting any more: answer it in the agent")
				}
				return err
			}
			if d == decide.Allow {
				fmt.Fprintln(cmd.OutOrStdout(), "Allowed once.")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "Denied.")
			}
			return nil
		},
	}
}
