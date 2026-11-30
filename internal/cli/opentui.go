package cli

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/huketo/herdr-cron/internal/herdr"
)

type openTUIResult struct {
	Type      string `json:"type"`
	Placement string `json:"placement"`
	Direction string `json:"direction,omitempty"`
}

// openTUICmd backs the plugin's `open` action. Keybindings can only name actions and the
// manifest only execs this binary, so opening the TUI pane from a key goes through here.
// The pane that had focus is recorded by Herdr in the new pane's HERDR_PLUGIN_CONTEXT_JSON,
// which is where the TUI's new-job form takes its default cwd from.
func openTUICmd(g *globals) *cobra.Command {
	var placement, direction string
	cmd := &cobra.Command{
		Use:   "open-tui",
		Short: "Open the TUI as a Herdr pane beside the focused pane",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			id := "cli:open-tui"
			client, err := herdr.New("")
			if err != nil {
				return failure(id, "herdr_unavailable", err.Error(), ExitError, nil)
			}
			pluginID := os.Getenv("HERDR_PLUGIN_ID")
			if pluginID == "" {
				pluginID = "huketo.herdr-cron"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if placement != "split" {
				direction = ""
			}
			if err := client.OpenPluginPane(ctx, pluginID, "tui", placement, direction); err != nil {
				// Herdr's own error codes are not herdr-cron's: they stay in the message, and
				// error.code is one of the two documented here (docs/spec/05-cli.md §2.1).
				code := "herdr_error"
				if errors.Is(err, herdr.ErrUnavailable) {
					code = "herdr_unavailable"
				}
				return failure(id, code, err.Error(), ExitError, nil)
			}
			emit(os.Stdout, g, Envelope{ID: id,
				Result: openTUIResult{Type: "tui_opened", Placement: placement, Direction: direction}})
			return nil
		},
	}
	cmd.Flags().StringVar(&placement, "placement", "split", "split | overlay | tab | zoomed")
	cmd.Flags().StringVar(&direction, "direction", "right", "right | down; for --placement split")
	return cmd
}
