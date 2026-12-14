package services

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const capAPIKeyID = "33333333-3333-4333-3333-333333333333"

func (e *sshIdentityCapE2E) requestForAPIKey(data string) (*models.APIKeySSHIdentityRequested, error) {
	return e.svc.RequestAPIKeySSHIdentity(context.Background(), &requests.APIKeySSHIdentityRequest{
		TenantID:  e.tenantID,
		APIKeyID:  capAPIKeyID,
		IPAddress: "10.0.0.7",
		Data:      data,
	})
}

func (e *sshIdentityCapE2E) apiKeyIdentities(t *testing.T) []models.SSHIdentity {
	t.Helper()

	identities, err := e.svc.ListAPIKeySSHIdentities(context.Background(), &requests.APIKeySSHIdentityList{
		KeyName:  e.apiKey,
		TenantID: e.tenantID,
	})
	require.NoError(t, err)

	return identities
}

func TestAPIKeySSHIdentityRequest(t *testing.T) {
	t.Run("binds the key to the API key that asked once an administrator allows it, with no code to type", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, fingerprint := newTestPublicKey(t)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		require.Equal(t, models.APIKeySSHIdentityOpened, requested.Outcome)
		require.NotEmpty(t, requested.Code)
		assert.Empty(t, e.apiKeyIdentities(t), "nothing binds before a member allows it")

		shown, err := e.svc.GetSSHApproval(context.Background(), e.ownerID, requested.Code)
		require.NoError(t, err)
		assert.Equal(t, models.SSHApprovalAPIKey, shown.Kind)
		assert.Equal(t, e.apiKey, shown.APIKeyName)
		assert.Equal(t, fingerprint, shown.Fingerprint)
		assert.Equal(t, "10.0.0.7", shown.IPAddress)

		code, err := e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: requested.Code})
		require.NoError(t, err)
		assert.Empty(t, code)

		identities := e.apiKeyIdentities(t)
		require.Len(t, identities, 1)
		assert.Equal(t, fingerprint, identities[0].Fingerprint)
		assert.Equal(t, models.PrincipalAPIKey, identities[0].PrincipalType)
		assert.Equal(t, capAPIKeyID, identities[0].PrincipalID)
	})

	t.Run("answers that a key the API key already holds is enrolled, and opens nothing", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: requested.Code})
		require.NoError(t, err)

		again, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		assert.Equal(t, models.APIKeySSHIdentityEnrolled, again.Outcome)
		assert.Empty(t, again.Code)
	})

	t.Run("lets only a member who manages SSH identities allow it", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)

		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.memberID, &requests.SSHApprovalConfirm{Code: requested.Code})
		require.ErrorIs(t, err, ErrRoleForbidden)
		assert.Empty(t, e.apiKeyIdentities(t))
	})

	t.Run("refuses a key a person already holds", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)
		_, err := e.create(e.memberID, data, nil)
		require.NoError(t, err)

		_, err = e.requestForAPIKey(data)
		require.ErrorIs(t, err, ErrSSHIdentityDuplicated)
	})

	t.Run("refuses what is not an OpenSSH public key", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)

		_, err := e.requestForAPIKey("not a key")
		require.ErrorIs(t, err, ErrSSHIdentityInvalid)
	})

	t.Run("keeps no confirmation code on an allowed request, and the gateway cannot redeem it", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: requested.Code})
		require.NoError(t, err)

		status, err := e.svc.GetSSHApprovalStatus(context.Background(), &requests.SSHApprovalStatus{Code: requested.Code})
		require.NoError(t, err)
		assert.Empty(t, status.ConfirmationCode)

		err = e.svc.RedeemSSHApproval(context.Background(), &requests.SSHApprovalRedeem{Code: requested.Code})
		require.ErrorIs(t, err, ErrSSHApprovalCodeNotFound)
	})

	t.Run("answers lapsed for a key the API key held once that has since expired", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)
		day := 1
		_, err := e.svc.CreateAPIKeySSHIdentity(context.Background(), &requests.APIKeySSHIdentityCreate{
			KeyName: e.apiKey, TenantID: e.tenantID, Data: data, ExpiresIn: &day,
		})
		require.NoError(t, err)

		e.advance(48 * time.Hour)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		assert.Equal(t, models.APIKeySSHIdentityLapsed, requested.Outcome)
		assert.Empty(t, requested.Code)
	})

	t.Run("refuses a request in a legacy namespace, where no SSH key of an API key is ever used", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		_, err := e.db.NewRaw("UPDATE namespaces SET legacy = true WHERE id = ?", e.tenantID).Exec(context.Background())
		require.NoError(t, err)

		_, err = e.requestForAPIKey(data)
		require.ErrorIs(t, err, ErrNamespaceLegacy)
	})

	t.Run("refuses to allow a key once the API key that asked has expired, binding nothing", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		requested, err := e.requestForAPIKey(data)
		require.NoError(t, err)

		expiresAt := now.Add(time.Minute).Unix()
		_, err = e.db.NewRaw("UPDATE api_keys SET expires_in = ? WHERE id = ?", expiresAt, capAPIKeyID).Exec(context.Background())
		require.NoError(t, err)
		e.advance(2 * time.Minute)

		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: requested.Code})
		require.ErrorIs(t, err, ErrAPIKeyNotFound)
		assert.Empty(t, e.apiKeyIdentities(t))
	})

	t.Run("allows a second request for a key the API key already got, changing nothing", func(t *testing.T) {
		e := setupSSHIdentityCapE2E(t)
		data, _ := newTestPublicKey(t)

		first, err := e.requestForAPIKey(data)
		require.NoError(t, err)
		second, err := e.requestForAPIKey(data)
		require.NoError(t, err)

		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: first.Code})
		require.NoError(t, err)
		_, err = e.svc.ConfirmSSHApproval(context.Background(), e.ownerID, &requests.SSHApprovalConfirm{Code: second.Code})
		require.NoError(t, err)

		assert.Len(t, e.apiKeyIdentities(t), 1)
	})
}
