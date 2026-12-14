package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/validator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthDeviceE2E_NameFromIdentity(t *testing.T) { //nolint:tparallel // the subtests share the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	for _, tc := range []struct {
		description string
		identity    string
		expected    string
	}{
		{description: "a MAC address", identity: "00:11:22:33:44:55", expected: "00-11-22-33-44-55"},
		{description: "an identity the name rule accepts", identity: "SN_1234-ab", expected: "sn_1234-ab"},
		{description: "an identity with dots", identity: "edge-07.factory", expected: "edge-07-factory"},
		{description: "an identity with shell syntax", identity: "edge-07.$(id>/tmp/x)", expected: "edge-07---id--tmp-x-"},
		{description: "an identity with whitespace", identity: "a\nb c", expected: "a-b-c"},
		{description: "an identity outside ASCII", identity: "café", expected: "caf-"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			uid := e.enrollAs(t, "", tc.identity, "pk-"+tc.identity, "")

			name := e.device(t, uid).Name
			assert.Equal(t, tc.expected, name)
			assert.NoError(t, validator.New().Var(name, validator.DeviceNameTag))
		})
	}
}

func TestAuthDeviceE2E_ReplaceKeepsANameOutsideTheRule(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := setupEnrollmentE2E(t)
	const identity = "edge-07.factory"

	old := e.enrollAs(t, "", identity, "pk-old", "")
	require.NoError(t, e.accept(ctx, old))
	_, err := e.db.ExecContext(ctx, "UPDATE devices SET name = ? WHERE id = ?", identity, old)
	require.NoError(t, err)
	e.disconnect(t, old)

	newcomer := e.enrollAs(t, "", identity, "pk-new", "")
	require.Equal(t, "edge-07-factory", e.device(t, newcomer).Name)

	require.NoError(t, e.accept(ctx, newcomer))

	require.Equal(t, models.DeviceStatusAccepted, e.status(t, newcomer))
	e.requireReplaced(t, newcomer, old, identity)
}
