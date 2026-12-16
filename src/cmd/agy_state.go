package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/junjieliang672/marmota/src/pkg/agysession"
)

// agyStateCommand is the title command of every agy session Marmota starts
// (agysession.StartArgs): agy runs it as the session's state changes, with
// the state on its stdin, which it keeps for Marmota by the tmux pane it
// runs in, and it prints the title agy gives the pane.
//
//	y agy-state --dir DIR
func agyStateCommand() *cli.Command {
	return &cli.Command{
		Name:   "agy-state",
		Usage:  "keep an agy session's state for Marmota (agy's title command)",
		Hidden: true,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "dir", Usage: "the folder the states are kept in", Required: true},
		},
		Action: func(_ context.Context, c *cli.Command) error {
			pane := os.Getenv("TMUX_PANE")
			if pane != "" {
				// A state not kept is a session shown as it last was: agy
				// goes on either way, so this never fails it.
				_ = agysession.Record(c.String("dir"), pane, os.Stdin)
			}
			fmt.Println("agy")
			return nil
		},
	}
}
