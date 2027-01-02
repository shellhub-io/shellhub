package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContainerPoliciesMigrationGrantsNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewStage(ctx, 81)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		tenant  = "22222222-2222-4222-8222-222222222222"
		ownerID = "11111111-1111-4111-8111-111111111111"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)

	require.NoError(t, provider.ApplyNext(ctx), "082 must apply cleanly")

	var granted int
	require.NoError(t, db.NewRaw("SELECT count(*) FROM container_policies").Scan(ctx, &granted))
	assert.Zero(t, granted, "an existing namespace gets no container access from the upgrade")
}
