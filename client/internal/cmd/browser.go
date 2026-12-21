package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

var errNotWebAddress = errors.New("the CLI opens only http and https addresses in the browser")

func browsable(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", errNotWebAddress, err)
	}

	if (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("%w: %q", errNotWebAddress, raw)
	}

	return nil
}

var startOpener = func(opener *exec.Cmd) error { return opener.Start() }

func openURL(ctx context.Context, raw string) error {
	if err := browsable(raw); err != nil {
		return err
	}

	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", raw) //nolint:gosec // a fixed opener, with an http or https URL browsable accepted
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", raw) //nolint:gosec // a fixed opener, with an http or https URL browsable accepted
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", raw) //nolint:gosec // a fixed opener, with an http or https URL browsable accepted
	}

	return startOpener(cmd)
}

var openBrowser = openURL
