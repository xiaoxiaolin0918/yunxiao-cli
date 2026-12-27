package cmd

import (
	"os"
	"testing"
)

// TestMain keeps command tests off the network. rootCmd's PersistentPreRun runs
// an opportunistic latest-release lookup when the update-check cache is stale.
// Tests usually point XDG_CONFIG_HOME at a fresh temp dir, so that cache is
// always stale and each command can wait on GitHub and Gitee for up to
// DefaultHintFetchTimeout. That delay makes timing assertions such as
// TestWorkitemCreatePrecheckTimeout fail on CI. Hint behavior itself is covered
// in internal/update, which calls MaybePrintUpdateHint directly.
func TestMain(m *testing.M) {
	if os.Getenv("YUNXIAO_UPDATE_CHECK") == "" {
		_ = os.Setenv("YUNXIAO_UPDATE_CHECK", "0")
	}
	os.Exit(m.Run())
}
