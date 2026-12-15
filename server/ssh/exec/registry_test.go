package exec_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/exec"
	"github.com/shellhub-io/shellhub/server/ssh/exec/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	tenantID  = "00000000-0000-4000-0000-000000000000"
	deviceID  = "2300230e3ca2f637636b4d025d2235269014865db5204b6d115386cbee89809c"
	userID    = "6c2b7a2e7a444b4c9e3b2f0c"
	grantID   = "5d1a6b1e-6a33-4a3b-8d2a-1e0b0c1d2e3f"
	sessionID = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00"
)

var owner = exec.Owner{Principal: models.Principal{Kind: models.PrincipalUser, ID: userID}, GrantID: grantID, TenantID: tenantID}

type liveness map[exec.Owner]error

func (l liveness) OwnerLive(_ context.Context, o exec.Owner) (bool, error) {
	err, dead := l[o]
	if !dead {
		return true, nil
	}

	return false, err
}

func newSession(t *testing.T) *mocks.MockSession {
	t.Helper()

	return newSessionWithID(t, sessionID)
}

func newSessionWithID(t *testing.T, id string) *mocks.MockSession {
	t.Helper()

	session := mocks.NewMockSession(t)
	session.On("ID").Return(id)

	return session
}

func TestRegistryDescribesTheSessionItAdds(t *testing.T) {
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	registry := exec.NewRegistry(clock.NewFixed(now))

	opened := registry.Add(owner, deviceID, "deploy", "check why nginx restarted", newSession(t))

	assert.Equal(t, exec.Opened{
		ID:          sessionID,
		DeviceUID:   deviceID,
		Username:    "deploy",
		Intent:      "check why nginx restarted",
		ExpiresAt:   now.Add(time.Hour),
		IdleTimeout: 300,
	}, opened)
}

func TestRegistryClosesTheSessionsOfAnOwnerThatIsNoLongerLiveAndNoOther(t *testing.T) {
	registry := exec.NewRegistry(clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)))

	first := newSessionWithID(t, "aa")
	second := newSessionWithID(t, "bb")
	registry.Add(owner, deviceID, "deploy", "one", first)
	registry.Add(owner, deviceID, "deploy", "two", second)

	otherGrant := exec.Owner{Principal: owner.Principal, GrantID: "another-grant", TenantID: tenantID}
	untouched := newSessionWithID(t, "cc")
	registry.Add(otherGrant, deviceID, "deploy", "three", untouched)

	unknown := exec.Owner{Principal: owner.Principal, GrantID: grantID, TenantID: "11111111-1111-4111-1111-111111111111"}
	unchecked := newSessionWithID(t, "dd")
	registry.Add(unknown, deviceID, "deploy", "four", unchecked)

	first.On("Close").Return(nil).Once()
	second.On("Close").Return(nil).Once()

	registry.Sweep(context.Background(), liveness{owner: nil, unknown: errors.New("store down")})

	for _, id := range []string{"aa", "bb"} {
		_, _, ok := registry.Acquire(id, owner)
		assert.False(t, ok, "a session of an owner that is no longer live answers as not found: %s", id)
	}

	_, release, ok := registry.Acquire("cc", otherGrant)
	require.True(t, ok, "another grant's session stays open")
	release()

	_, release, ok = registry.Acquire("dd", unknown)
	require.True(t, ok, "a session whose owner could not be checked stays open until the next sweep")
	release()

	untouched.AssertNotCalled(t, "Close")
	unchecked.AssertNotCalled(t, "Close")
}

func TestRegistryClosesWhatTheMatchNames(t *testing.T) {
	registry := exec.NewRegistry(clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)))

	revoked := newSessionWithID(t, "aa")
	registry.Add(owner, deviceID, "deploy", "one", revoked)

	otherGrant := exec.Owner{Principal: owner.Principal, GrantID: "another-grant", TenantID: tenantID}
	untouched := newSessionWithID(t, "bb")
	registry.Add(otherGrant, deviceID, "deploy", "two", untouched)

	revoked.On("Close").Return(nil).Once()

	registry.CloseWhere(func(o exec.Owner) bool { return o.GrantID == grantID })

	_, _, ok := registry.Acquire("aa", owner)
	assert.False(t, ok)

	_, release, ok := registry.Acquire("bb", otherGrant)
	require.True(t, ok)
	release()

	untouched.AssertNotCalled(t, "Close")
}

func TestRegistryClosesASessionLeftIdle(t *testing.T) {
	clk := clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	registry := exec.NewRegistry(clk)
	session := newSession(t)

	registry.Add(owner, deviceID, "deploy", "", session)

	clk.Advance(exec.IdleTimeout - time.Second)
	registry.Sweep(context.Background(), nil)

	_, release, ok := registry.Acquire(sessionID, owner)
	require.True(t, ok, "a session used within the idle window stays open")
	release()

	clk.Advance(exec.IdleTimeout - time.Second)
	registry.Sweep(context.Background(), nil)

	_, release, ok = registry.Acquire(sessionID, owner)
	require.True(t, ok, "using a session restarts its idle timer")
	release()

	session.On("Close").Return(nil).Once()

	clk.Advance(exec.IdleTimeout)
	registry.Sweep(context.Background(), nil)

	_, _, ok = registry.Acquire(sessionID, owner)
	assert.False(t, ok)
}

func TestRegistryKeepsASessionRunningACommandPastTheIdleWindow(t *testing.T) {
	clk := clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	registry := exec.NewRegistry(clk)
	session := newSession(t)

	registry.Add(owner, deviceID, "deploy", "", session)

	_, release, ok := registry.Acquire(sessionID, owner)
	require.True(t, ok)

	clk.Advance(exec.IdleTimeout + time.Minute)
	registry.Sweep(context.Background(), nil)

	release()

	_, release, ok = registry.Acquire(sessionID, owner)
	require.True(t, ok, "a long command is not idleness")
	release()
}

func TestRegistryClosesASessionAtItsLifetimeHoweverBusy(t *testing.T) {
	clk := clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	registry := exec.NewRegistry(clk)
	session := newSession(t)

	registry.Add(owner, deviceID, "deploy", "", session)

	for elapsed := time.Minute; elapsed < exec.MaxLifetime; elapsed += time.Minute {
		clk.Advance(time.Minute)

		_, release, ok := registry.Acquire(sessionID, owner)
		require.True(t, ok)
		release()
	}

	_, release, ok := registry.Acquire(sessionID, owner)
	require.True(t, ok)

	session.On("Close").Return(nil).Once()

	clk.Advance(time.Minute)
	registry.Sweep(context.Background(), nil)
	release()

	_, _, ok = registry.Acquire(sessionID, owner)
	assert.False(t, ok, "a session running a command closes at its lifetime all the same")
}

func TestRegistryAnswersOnlyTheOwnerInItsNamespace(t *testing.T) {
	registry := exec.NewRegistry(clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)))
	registry.Add(owner, deviceID, "deploy", "", newSession(t))

	otherGrant := exec.Owner{Principal: owner.Principal, GrantID: "another-grant", TenantID: tenantID}
	_, _, ok := registry.Acquire(sessionID, otherGrant)
	assert.False(t, ok, "the same person through another AI client is another owner")

	elsewhere := exec.Owner{Principal: owner.Principal, GrantID: grantID, TenantID: "11111111-1111-4111-1111-111111111111"}
	_, _, ok = registry.Acquire(sessionID, elsewhere)
	assert.False(t, ok)

	assert.False(t, registry.Remove(sessionID, otherGrant))
}
