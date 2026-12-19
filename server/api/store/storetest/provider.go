package storetest

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// StoreProvider lets the same suite run against different database backends.
type StoreProvider interface {
	Store() store.Store

	// Clock returns the clock the store reads, which a test moves instead of the wall clock.
	Clock() *clock.Fixed

	// Call CleanDatabase before each test to isolate its data.
	CleanDatabase(t *testing.T) error

	// Close releases the backend's resources after the suite finishes.
	Close(t *testing.T) error
}
