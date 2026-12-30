package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

const (
	revokeOwnerID  = "11111111-1111-4111-8111-111111111111"
	revokeTenantID = "22222222-2222-4222-8222-222222222222"
)

func seedAccountInvitation(t *testing.T, ctx context.Context, db *bun.DB, id, name, status string) {
	t.Helper()

	execSQL(t, ctx, db, `INSERT INTO user_invitations (id, email, status, created_at, updated_at)
		VALUES (?, ?, ?, now(), now())`, id, name+"@example.com", status)
}

func seedInvitedAccount(t *testing.T, ctx context.Context, db *bun.DB, id, name string) {
	t.Helper()

	seedAccountInvitation(t, ctx, db, id, name, "accepted")
	seedUser(t, ctx, db, id, name)
}

func revokeStage(t *testing.T, ctx context.Context) (*pgprovider.Stage, *bun.DB) {
	t.Helper()

	provider, err := pgprovider.NewStage(ctx, 79)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()
	seedUser(t, ctx, db, revokeOwnerID, "owner")
	seedNamespace(t, ctx, db, revokeTenantID, "ns", revokeOwnerID, fixtureTime)

	return provider, db
}

func TestRevokeCopiedInvitationLinkAdmissionsMigration_cancelsRedeemableInvitations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, db := revokeStage(t, ctx)

	const (
		accountlessInvitee   = "44444444-4444-4444-8444-444444444444"
		expiredInvitee       = "55555555-5555-4555-8555-555555555555"
		rejectingInvitee     = "77777777-7777-4777-8777-777777777777"
		sinceRegistered      = "88888888-8888-4888-8888-888888888888"
		unconfirmedInvitee   = "99999999-9999-4999-8999-999999999999"
		neverExpiringInvitee = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		establishedInvitee   = "33333333-3333-4333-8333-333333333333"
		onceInvitedInvitee   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)

	seedAccountInvitation(t, ctx, db, accountlessInvitee, "accountless", "pending")
	seedAccountInvitation(t, ctx, db, expiredInvitee, "expired", "pending")
	seedAccountInvitation(t, ctx, db, rejectingInvitee, "rejecting", "pending")
	seedAccountInvitation(t, ctx, db, neverExpiringInvitee, "never-expiring", "pending")
	seedInvitedAccount(t, ctx, db, sinceRegistered, "since-registered")
	seedInvitedAccount(t, ctx, db, onceInvitedInvitee, "once-invited")
	seedUser(t, ctx, db, establishedInvitee, "established")
	seedUser(t, ctx, db, unconfirmedInvitee, "unconfirmed")
	execSQL(t, ctx, db, "UPDATE users SET created_at = now() - interval '30 days' WHERE id IN (?, ?, ?)",
		establishedInvitee, onceInvitedInvitee, unconfirmedInvitee)
	execSQL(t, ctx, db, "UPDATE users SET status = 'not-confirmed' WHERE id = ?", unconfirmedInvitee)

	const (
		inOneDay  = "1 day"
		oneDayAgo = "-1 day"
		never     = ""
	)

	invitations := []struct {
		id       string
		invitee  string
		status   string
		expires  string
		expected string
		reason   string
	}{
		{invitationID("a"), accountlessInvitee, "pending", inOneDay, "cancelled", "a redeemable invitation to a person with no account is cancelled"},
		{invitationID("b"), sinceRegistered, "pending", inOneDay, "cancelled", "a redeemable invitation to an account registered after it was sent is cancelled"},
		{invitationID("c"), unconfirmedInvitee, "pending", inOneDay, "cancelled", "a redeemable invitation to an account nobody confirmed is cancelled"},
		{invitationID("d"), establishedInvitee, "pending", inOneDay, "pending", "an invitation to a confirmed account that existed before it is untouched"},
		{invitationID("2"), onceInvitedInvitee, "pending", inOneDay, "pending", "an invitation to a confirmed account that an earlier invitation created is untouched"},
		{invitationID("e"), expiredInvitee, "pending", oneDayAgo, "pending", "an expired invitation is untouched"},
		{invitationID("f"), neverExpiringInvitee, "pending", never, "pending", "an invitation with no expiry, which no code redeems, is untouched"},
		{invitationID("1"), rejectingInvitee, "rejected", inOneDay, "rejected", "an invitation that is not pending is untouched"},
	}

	for _, invitation := range invitations {
		execSQL(t, ctx, db, `INSERT INTO membership_invitations
			(id, tenant_id, user_id, invited_by, role, status, status_updated_at, expires_at, invitations, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'administrator', ?, ?, now() + NULLIF(?, '')::interval, 1,
				now() - interval '2 days', now() - interval '2 days')`,
			invitation.id, revokeTenantID, invitation.invitee, revokeOwnerID, invitation.status, fixtureTime, invitation.expires)
	}

	require.NoError(t, provider.ApplyNext(ctx), "080 must apply cleanly")

	for _, invitation := range invitations {
		assert.Equal(t, invitation.expected, invitationStatus(t, ctx, db, invitation.id), invitation.reason)
	}

	var statusUpdatedAt time.Time
	require.NoError(t, db.NewRaw("SELECT status_updated_at FROM membership_invitations WHERE id = ?", invitationID("a")).
		Scan(ctx, &statusUpdatedAt))
	assert.True(t, statusUpdatedAt.After(fixtureTime), "the cancellation records when it happened")

	require.NoError(t, provider.Rollback(ctx), "080 must roll back cleanly")

	assert.Equal(t, "cancelled", invitationStatus(t, ctx, db, invitationID("a")), "rolling back does not revive a cancelled invitation")
}

func TestRevokeCopiedInvitationLinkAdmissionsMigration_deletesInvitedAccountsNobodyVouchedFor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, db := revokeStage(t, ctx)

	const (
		unconfirmedInvited      = "44444444-4444-4444-8444-444444444444"
		awaitingApprovalInvited = "55555555-5555-4555-8555-555555555555"
		liveInvited             = "77777777-7777-4777-8777-777777777777"
		unconfirmedByAdmin      = "88888888-8888-4888-8888-888888888888"
		unconfirmedSignedIn     = "99999999-9999-4999-8999-999999999999"
		unconfirmedOwner        = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		ownedTenantID           = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)

	seedInvitedAccount(t, ctx, db, unconfirmedInvited, "unconfirmed-invited")
	seedInvitedAccount(t, ctx, db, awaitingApprovalInvited, "awaiting-approval-invited")
	seedInvitedAccount(t, ctx, db, liveInvited, "live-invited")
	seedInvitedAccount(t, ctx, db, unconfirmedSignedIn, "unconfirmed-signed-in")
	seedInvitedAccount(t, ctx, db, unconfirmedOwner, "unconfirmed-owner")
	seedUser(t, ctx, db, unconfirmedByAdmin, "unconfirmed-by-admin")
	seedNamespace(t, ctx, db, ownedTenantID, "owned", unconfirmedOwner, fixtureTime)

	execSQL(t, ctx, db, "UPDATE users SET status = 'not-confirmed' WHERE id IN (?, ?, ?, ?)",
		unconfirmedInvited, unconfirmedByAdmin, unconfirmedSignedIn, unconfirmedOwner)
	execSQL(t, ctx, db, "UPDATE users SET awaiting_approval = true WHERE id = ?", awaitingApprovalInvited)
	execSQL(t, ctx, db, "UPDATE users SET last_login = now() WHERE id = ?", unconfirmedSignedIn)

	accounts := []struct {
		id      string
		deleted bool
		reason  string
	}{
		{unconfirmedInvited, true, "an invited account nobody confirmed is deleted"},
		{awaitingApprovalInvited, true, "an invited account no admin approved is deleted"},
		{liveInvited, false, "an invited account that is live stays a member"},
		{unconfirmedByAdmin, false, "an account that no invitation created stays a member"},
		{unconfirmedSignedIn, false, "an account that has signed in stays a member"},
		{unconfirmedOwner, false, "an account that owns a namespace stays a member"},
	}

	for _, account := range accounts {
		execSQL(t, ctx, db, `INSERT INTO memberships (user_id, namespace_id, created_at, updated_at, role)
			VALUES (?, ?, now(), now(), 'administrator')`, account.id, revokeTenantID)
	}

	require.NoError(t, provider.ApplyNext(ctx), "080 must apply cleanly")

	countOf := func(query, id string) int {
		t.Helper()

		var count int
		require.NoError(t, db.NewRaw(query, id).Scan(ctx, &count))

		return count
	}

	for _, account := range accounts {
		kept := 1
		if account.deleted {
			kept = 0
		}

		assert.Equal(t, kept, countOf("SELECT count(*) FROM users WHERE id = ?", account.id), account.reason)
		assert.Equal(t, kept, countOf("SELECT count(*) FROM memberships WHERE user_id = ?", account.id), account.reason)
	}

	assert.Zero(t, countOf("SELECT count(*) FROM user_invitations WHERE id = ?", unconfirmedInvited),
		"the address of a deleted account can be invited as a person with no account")
	assert.Equal(t, 1, countOf("SELECT count(*) FROM namespaces WHERE id = ?", ownedTenantID),
		"the namespace of an account that owns one survives")
}
