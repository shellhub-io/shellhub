//go:build windows

package cmd

import (
	"context"
	"os"
	"time"
)

const resizePoll = 250 * time.Millisecond

func watchResize(ctx context.Context, out *os.File, resized func()) func() {
	done := make(chan struct{})

	go func() {
		ticker := time.NewTicker(resizePoll)
		defer ticker.Stop()

		cols, rows := terminalSize(out)

		for {
			select {
			case <-ticker.C:
				if c, r := terminalSize(out); c != cols || r != rows {
					cols, rows = c, r
					resized()
				}
			case <-ctx.Done():
				return
			case <-done:
				return
			}
		}
	}()

	return func() { close(done) }
}
