package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/shellhub-io/shellhub/client/internal/cmd"
)

// ClientVersion is set at build time.
var ClientVersion = "latest"

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM) //nolint:forbidigo // the root of the process
	defer stop()

	if err := cmd.NewRootCommand(ClientVersion).ExecuteContext(ctx); err != nil {
		if code, ok := errors.AsType[cmd.ExitStatusError](err); ok {
			return int(code)
		}

		_, _ = fmt.Fprintln(os.Stderr, "Error:", cmd.Printable(err.Error()))

		if _, ok := errors.AsType[*cmd.EndedError](err); ok {
			return cmd.ExitForwardEnded
		}

		return 1
	}

	return 0
}

func main() {
	os.Exit(run())
}
