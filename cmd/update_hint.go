package cmd

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/update"
	"github.com/yunxiao-cli/yunxiao/internal/version"
)

// maybeStartUpdateHint kicks an opportunistic Latest Release check.
// Sync with a short timeout when the 24h cache is stale; never fails the user command.
func maybeStartUpdateHint(cmd *cobra.Command) {
	if cmd == nil {
		return
	}
	// Skip cobra internals (help is fine to hint on when format allows).
	// Use the command path: `completion bash` has leaf name bash, and shell
	// completion invokes the hidden __complete / __completeNoDesc commands.
	name := updateHintSkipName(cmd)
	dir, err := config.Dir()
	if err != nil || dir == "" {
		return
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	update.MaybePrintUpdateHint(ctx, update.HintConfig{
		CurrentVersion: version.Version,
		CommandName:    name,
		ConfigDir:      dir,
		Disabled:       update.UpdateCheckDisabled(),
	})
}

// updateHintSkipName returns a name that ShouldSkipUpdateHint recognizes when
// cmd is completion itself, a completion shell subcommand, or cobra's hidden
// completion protocol commands. Otherwise it returns the leaf command name.
func updateHintSkipName(cmd *cobra.Command) string {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "completion", "update", "self-update", "__complete", "__completeNoDesc":
			return c.Name()
		}
	}
	return cmd.Name()
}
