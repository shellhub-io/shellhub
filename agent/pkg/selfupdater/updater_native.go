//go:build !docker

package selfupdater

import "context"

// NewUpdater returns the [Updater] for an agent installed as a plain binary, reporting version
// as the one currently running. It ignores the context and never returns an error.
func NewUpdater(_ context.Context, version string) (Updater, error) {
	return &nativeUpdater{version}, nil
}
