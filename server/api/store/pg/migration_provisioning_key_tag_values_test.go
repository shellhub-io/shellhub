package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvisioningKeyTagValuesMigration(t *testing.T) { //nolint:tparallel // the steps run in order against the one database this test sets up
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 85)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	valueColumns := func(t *testing.T) int {
		t.Helper()

		var columns int
		require.NoError(t, db.NewRaw(`
			SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'provisioning_key_tags' AND column_name = 'value' AND is_nullable = 'YES'
		`).Scan(ctx, &columns))

		return columns
	}

	require.NoError(t, provider.ApplyNext(ctx))

	t.Run("adds a nullable value, so an existing tag stays a plain label", func(t *testing.T) {
		assert.Equal(t, 1, valueColumns(t))
	})

	t.Run("a rollback drops the value", func(t *testing.T) {
		require.NoError(t, provider.Rollback(ctx))
		assert.Zero(t, valueColumns(t))
	})
}
