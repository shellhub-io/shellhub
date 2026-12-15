package cmd

import (
	"context"
	"os/exec"
	"runtime"
)

func openURL(ctx context.Context, url string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", url) //nolint:gosec // a fixed opener, with the login URL this command built
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url) //nolint:gosec // a fixed opener, with the login URL this command built
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", url) //nolint:gosec // a fixed opener, with the login URL this command built
	}

	return cmd.Start()
}

var openBrowser = openURL
