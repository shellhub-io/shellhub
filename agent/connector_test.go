package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type finishingUpdater struct {
	finished int
	err      error
}

func (*finishingUpdater) CurrentVersion() (*semver.Version, error) {
	return nil, errors.New("not asked")
}

func (*finishingUpdater) ApplyUpdate(*semver.Version) error { return errors.New("not asked") }

func (u *finishingUpdater) CompleteUpdate() error {
	u.finished++

	return u.err
}

func TestARetiredConnectorFinishesItsUpdateAndStaysUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		updater := new(finishingUpdater)
		ended := make(chan error, 1)

		go func() { ended <- retireConnector(ctx, updater) }()

		synctest.Wait()
		assert.Equal(t, 1, updater.finished)
		assert.Empty(t, ended, "docker would start it again forever")

		stop()
		require.NoError(t, <-ended)
	})
}

func TestARetiredConnectorReturnsTheErrorOfAnUnfinishedUpdate(t *testing.T) {
	failure := errors.New("the old container is still there")

	require.ErrorIs(t, retireConnector(t.Context(), &finishingUpdater{err: failure}), failure)
}

func TestTheAgentStillTakesTheConnectorCommand(t *testing.T) {
	command, rest, err := newRootCommand().Find([]string{"connector"})
	require.NoError(t, err)

	assert.Equal(t, "connector", command.Name())
	assert.Empty(t, rest)
}
