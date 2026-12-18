package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *Suite) newPendingApproval(t *testing.T, tenantID, code string, expiresAt time.Time) {
	t.Helper()

	require.NoError(t, s.provider.Store().SSHApprovalCreate(context.Background(), &models.SSHApproval{
		Code:        code,
		TenantID:    tenantID,
		Kind:        models.SSHApprovalIdentity,
		SessionUID:  "session-" + code,
		SSHID:       "user@device." + tenantID,
		DeviceUID:   "device-" + code,
		DeviceName:  "device",
		Username:    "root",
		IPAddress:   "10.0.0.1",
		Fingerprint: "SHA256:" + code,
		Data:        []byte("ssh-ed25519 AAAA"),
		State:       models.SSHApprovalPending,
		RequestedAt: expiresAt.Add(-time.Minute),
		ExpiresAt:   expiresAt,
	}))
}

// TestSSHApprovalExpiryHidesTheRow verifies an approval past its expiry is reported as not found
// while the row survives, so a parked login fails closed before the cron prunes it.
func (s *Suite) TestSSHApprovalExpiryHidesTheRow(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	now := s.Clock().Now().UTC().Truncate(time.Second)

	s.newPendingApproval(t, tenantID, "AAAA1111", now.Add(time.Minute))

	approval, err := st.SSHApprovalGet(ctx, "AAAA1111", now)
	require.NoError(t, err)
	require.NotNil(t, approval)
	assert.Equal(t, models.SSHApprovalPending, approval.State)
	assert.Equal(t, models.SSHApprovalIdentity, approval.Kind)

	_, err = st.SSHApprovalGet(ctx, "AAAA1111", now.Add(2*time.Minute))
	assert.Error(t, err)
}

// TestSSHApprovalDecideIsClaimedOnce verifies the move out of pending is the single-use claim.
func (s *Suite) TestSSHApprovalDecideIsClaimedOnce(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	now := s.Clock().Now().UTC().Truncate(time.Second)

	s.newPendingApproval(t, tenantID, "BBBB2222", now.Add(time.Minute))

	days, version := 30, 2
	claimed, err := st.SSHApprovalDecide(ctx, "BBBB2222", models.SSHApprovalDecision{
		State:               models.SSHApprovalConfirmed,
		DecidedBy:           userID,
		DecidedTokenVersion: &version,
		ConfirmationCode:    "CONF1234",
		IdentityExpiresIn:   &days,
	}, now)
	require.NoError(t, err)
	assert.True(t, claimed)

	claimedAgain, err := st.SSHApprovalDecide(ctx, "BBBB2222", models.SSHApprovalDecision{
		State:             models.SSHApprovalRejected,
		DecidedBy:         userID,
		ConfirmationCode:  "",
		IdentityExpiresIn: nil,
	}, now)
	require.NoError(t, err)
	assert.False(t, claimedAgain, "a second submit must not overwrite the decision")

	approval, err := st.SSHApprovalGet(ctx, "BBBB2222", now)
	require.NoError(t, err)
	assert.Equal(t, models.SSHApprovalConfirmed, approval.State)
	assert.Equal(t, userID, approval.DecidedBy)
	require.NotNil(t, approval.DecidedTokenVersion)
	assert.Equal(t, 2, *approval.DecidedTokenVersion)
	assert.Equal(t, "CONF1234", approval.ConfirmationCode,
		"the code the person types at their terminal has to survive the round trip, and this is the only seam with a real database")
	require.NotNil(t, approval.IdentityExpiresIn)
	assert.Equal(t, 30, *approval.IdentityExpiresIn)
}

// TestSSHApprovalRedeemTakesTheConfirmedApprovalOnce verifies an approval binds only with its
// confirmation code, only once confirmed, and only once.
func (s *Suite) TestSSHApprovalRedeemTakesTheConfirmedApprovalOnce(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	now := s.Clock().Now().UTC().Truncate(time.Second)

	s.newPendingApproval(t, tenantID, "EEEE5555", now.Add(time.Minute))

	_, err := st.SSHApprovalRedeem(ctx, "EEEE5555", "", now)
	require.ErrorIs(t, err, store.ErrNoDocuments, "a pending approval has nothing to bind")

	days := 7
	claimed, err := st.SSHApprovalDecide(ctx, "EEEE5555", models.SSHApprovalDecision{
		State:             models.SSHApprovalConfirmed,
		DecidedBy:         userID,
		ConfirmationCode:  "CONF5555",
		IdentityExpiresIn: &days,
	}, now)
	require.NoError(t, err)
	require.True(t, claimed)

	_, err = st.SSHApprovalRedeem(ctx, "EEEE5555", "WRONG555", now)
	require.ErrorIs(t, err, store.ErrNoDocuments, "the approval binds only with the code the console showed")

	_, err = st.SSHApprovalRedeem(ctx, "EEEE5555", "CONF5555", now.Add(2*time.Minute))
	require.ErrorIs(t, err, store.ErrNoDocuments, "an expired approval binds nothing")

	approval, err := st.SSHApprovalRedeem(ctx, "EEEE5555", "CONF5555", now)
	require.NoError(t, err)
	assert.Equal(t, userID, approval.DecidedBy)
	assert.Equal(t, "SHA256:EEEE5555", approval.Fingerprint)
	assert.Equal(t, []byte("ssh-ed25519 AAAA"), approval.Data)
	require.NotNil(t, approval.IdentityExpiresIn)
	assert.Equal(t, 7, *approval.IdentityExpiresIn)

	_, err = st.SSHApprovalRedeem(ctx, "EEEE5555", "CONF5555", now)
	require.ErrorIs(t, err, store.ErrNoDocuments, "a second redeem must not bind again")
}

// TestSSHApprovalCleanupRemovesOnlyTheExpired verifies the cron prunes by expiry alone.
func (s *Suite) TestSSHApprovalCleanupRemovesOnlyTheExpired(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	now := s.Clock().Now().UTC().Truncate(time.Second)

	s.newPendingApproval(t, tenantID, "CCCC3333", now.Add(-time.Hour))
	s.newPendingApproval(t, tenantID, "DDDD4444", now.Add(time.Hour))

	removed, err := st.SSHApprovalCleanup(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, int64(1), removed)

	alive, err := st.SSHApprovalGet(ctx, "DDDD4444", now)
	require.NoError(t, err)
	assert.Equal(t, "DDDD4444", alive.Code)
}

// TestSSHApprovalKeepsTheAPIKeyThatAsked verifies an API key's request to enroll an SSH key
// remembers the key that asked, and goes when that key is deleted.
func (s *Suite) TestSSHApprovalKeepsTheAPIKeyThatAsked(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	apiKeyID := s.CreateAPIKeyID(t, tenantID)
	now := s.Clock().Now().UTC().Truncate(time.Second)

	require.NoError(t, st.SSHApprovalCreate(ctx, &models.SSHApproval{
		Code:        "CCCC3333",
		TenantID:    tenantID,
		Kind:        models.SSHApprovalAPIKey,
		APIKeyID:    apiKeyID,
		IPAddress:   "10.0.0.1",
		Fingerprint: "SHA256:CCCC3333",
		Data:        []byte("ssh-ed25519 AAAA"),
		State:       models.SSHApprovalPending,
		RequestedAt: now,
		ExpiresAt:   now.Add(time.Minute),
	}))

	approval, err := st.SSHApprovalGet(ctx, "CCCC3333", now)
	require.NoError(t, err)
	assert.Equal(t, models.SSHApprovalAPIKey, approval.Kind)
	assert.Equal(t, apiKeyID, approval.APIKeyID)

	apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyUUIDResolver, apiKeyID)
	require.NoError(t, err)
	require.NoError(t, st.APIKeyDelete(ctx, apiKey))

	_, err = st.SSHApprovalGet(ctx, "CCCC3333", now)
	assert.ErrorIs(t, err, store.ErrNoDocuments, "deleting the API key takes its pending request with it")
}
