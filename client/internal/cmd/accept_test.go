package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	pairingCode = "Y9BD55MV"
	deviceCode  = "K7MNP2RS"
	pairedUID   = "paired-uid"
	pendingUID  = "pending-uid"
)

func runStdout(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	root := NewRootCommand("test")

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)

	err := root.ExecuteContext(t.Context())

	return stdout.String(), stderr.String(), err
}

func pairingPreview() models.DeviceLoginCodePreview {
	return models.DeviceLoginCodePreview{ //nolint:exhaustruct // a pairing code names no device yet
		Kind:     models.DeviceLoginCodeKindPairing,
		Name:     "web01",
		Identity: &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
		Info:     &models.DeviceInfo{PrettyName: "Ubuntu 24.04"}, //nolint:exhaustruct // the name is what the CLI shows
	}
}

func devicePreview(tenant string) models.DeviceLoginCodePreview {
	return models.DeviceLoginCodePreview{
		Kind:      models.DeviceLoginCodeKindDevice,
		UID:       pendingUID,
		Name:      "db01",
		Identity:  &models.DeviceIdentity{MAC: "11:22:33:44:55:66"},
		Info:      &models.DeviceInfo{PrettyName: "Debian 12"}, //nolint:exhaustruct // the name is what the CLI shows
		Namespace: names[tenant],
		TenantID:  tenant,
		Status:    models.DeviceStatusPending,
	}
}

func acceptingServer(tenants ...string) *fakeServer {
	return &fakeServer{ //nolint:exhaustruct // the remaining fields keep their defaults
		tenants: tenants,
		codes: map[string]models.DeviceLoginCodePreview{
			pairingCode: pairingPreview(),
			deviceCode:  devicePreview(tenants[0]),
		},
		pairedDevice: models.Device{UID: pairedUID, Name: "web01", Online: true}, //nolint:exhaustruct // the remaining fields keep their defaults
		devices: map[string][]models.Device{
			tenants[0]: {{UID: pendingUID, Name: "db01", Online: false}}, //nolint:exhaustruct // the remaining fields keep their defaults
		},
	}
}

func TestDeviceAcceptTakesTheCodeInEveryFormTheAgentPrints(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant)

	_, err := login(t, server)
	require.NoError(t, err)

	for _, form := range []string{"Y9BD55MV", "y9bd-55mv", "https://shellhub.example.com/accept-device?code=Y9BD55MV"} {
		out, stderr, err := runStdout(t, "device", "accept", form)
		require.NoError(t, err, form)
		assert.Equal(t, "acme.web01 joined acme as your device\n", out)
		assert.Contains(t, stderr, "web01 (aa:bb:cc:dd:ee:ff, Ubuntu 24.04)", "the device is described before it is accepted")
	}

	server.mu.Lock()
	defer server.mu.Unlock()
	require.Len(t, server.accepts, 3)

	for _, call := range server.accepts {
		assert.Equal(t, acceptCall{code: pairingCode, uid: "", tenant: acmeTenant, replace: false}, call)
	}
}

func TestDeviceAcceptRefusesWhatIsNotACode(t *testing.T) {
	isolate(t)

	_, err := run(t, "device", "accept", "not-a-code")
	require.ErrorIs(t, err, errNotADeviceCode)

	_, err = run(t, "device", "accept", "ABCD0123")
	require.ErrorIs(t, err, errNotADeviceCode, "0 and 1 are not in the code alphabet")
}

func TestDeviceAcceptPutsAPairingWhereTheNamespacePrecedenceSays(t *testing.T) {
	for name, tc := range map[string]struct {
		env    string
		flag   string
		saved  string
		tenant string
		err    bool
		only   bool
	}{
		"the flag":                      {flag: "beta", tenant: betaTenant},
		"the environment":               {env: "beta", tenant: betaTenant},
		"the saved default":             {saved: "beta", tenant: betaTenant},
		"the flag over the environment": {flag: "acme", env: "beta", tenant: acmeTenant},
		"none, with two namespaces":     {err: true},
		"the only namespace":            {tenant: acmeTenant, only: true},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			t.Setenv(namespaceEnv, tc.env)

			server := acceptingServer(acmeTenant, betaTenant)
			if tc.only {
				server = acceptingServer(acmeTenant)
			}

			_, err := login(t, server)
			require.NoError(t, err)

			if tc.saved != "" {
				_, err = run(t, "namespace", "use", tc.saved)
				require.NoError(t, err)
			}

			args := []string{"device", "accept", pairingCode}
			if tc.flag != "" {
				args = append(args, "-n", tc.flag)
			}

			_, err = run(t, args...)
			if tc.err {
				require.ErrorContains(t, err, "acme, beta")

				return
			}

			require.NoError(t, err)

			server.mu.Lock()
			defer server.mu.Unlock()
			require.Len(t, server.accepts, 1)
			assert.Equal(t, tc.tenant, server.accepts[0].tenant)
		})
	}
}

func TestDeviceAcceptRefusesAPairingIntoALegacyNamespaceBeforeAsking(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant)
	server.legacy = map[string]bool{acmeTenant: true}

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "accept", pairingCode)
	require.ErrorIs(t, err, errPairingIsLegacy)

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.accepts, "the server is not asked")
}

func TestDeviceAcceptTakesADeviceCodeWhereItBelongs(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant, betaTenant)

	_, err := login(t, server)
	require.NoError(t, err)

	out, _, err := runStdout(t, "device", "accept", deviceCode)
	require.NoError(t, err, "a device code needs no namespace, with two ticked")
	assert.Equal(t, "acme.db01 accepted\n", out)

	server.mu.Lock()
	calls := server.accepts
	server.mu.Unlock()
	require.Len(t, calls, 1)
	assert.Equal(t, acceptCall{code: "", uid: pendingUID, tenant: acmeTenant, replace: false}, calls[0])

	_, err = run(t, "device", "accept", deviceCode, "-n", "beta")
	require.ErrorContains(t, err, "-n names beta, but the code belongs to acme")
}

func TestDeviceAcceptLooksPastANamespaceTheSignInNoLongerReaches(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant, betaTenant)
	server.codes[deviceCode] = devicePreview(betaTenant)
	server.devices = map[string][]models.Device{betaTenant: {{UID: pendingUID, Name: "db01", Online: true}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.refusedTenant = acmeTenant
	server.mu.Unlock()

	out, _, err := runStdout(t, "device", "accept", deviceCode)
	require.NoError(t, err, "a namespace that refuses the token does not stop the search")
	assert.Equal(t, "beta.db01 accepted\n", out)
}

func TestDeviceAcceptReportsAnUnknownCodeAsNotFoundWhateverTheLastNamespaceSaid(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant, betaTenant)

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.refusedTenant = betaTenant
	server.mu.Unlock()

	_, err = run(t, "device", "accept", "ZZZZ2222")
	require.ErrorIs(t, err, client.ErrNotFound, "a refusal from the last namespace does not stand in for the answer")
}

func TestDeviceAcceptCannotSeeADeviceOutsideTheSignIn(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(betaTenant)
	server.codes[deviceCode] = devicePreview(acmeTenant)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "accept", deviceCode)
	require.ErrorIs(t, err, client.ErrNotFound, "the server shows a device only in the namespace the request acts in")
	require.ErrorContains(t, err, "a namespace your sign-in does not cover", "the person learns where else the code may be")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.accepts)
}

func TestDeviceAcceptNamesTheDeviceAReplacementWouldRemove(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant)
	server.replaceAsks = "web01-old"

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "accept", pairingCode)
	require.ErrorContains(t, err, `replaces the offline device "web01-old"; add --replace to confirm`)
	require.ErrorIs(t, err, client.ErrConflict)

	_, err = run(t, "device", "accept", pairingCode, "--replace")
	require.NoError(t, err)

	server.mu.Lock()
	defer server.mu.Unlock()
	require.Len(t, server.accepts, 2)
	assert.False(t, server.accepts[0].replace)
	assert.True(t, server.accepts[1].replace)
}

func TestDeviceAcceptSaysWhenNoNamespaceKnowsTheCode(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant)
	delete(server.codes, pairingCode)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "accept", pairingCode)
	require.ErrorIs(t, err, client.ErrNotFound)
	require.ErrorContains(t, err, "code "+pairingCode+": not found")
}

func TestDeviceAcceptNamesTheNamespaceThatRefusedIt(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server := acceptingServer(acmeTenant)
	server.forbidAccept = true

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "accept", pairingCode)
	require.ErrorIs(t, err, client.ErrForbidden)
	require.ErrorContains(t, err, "acme: you may not accept devices here")
}

func TestDeviceAcceptPrintsJSONAndNothingElse(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, acceptingServer(acmeTenant))
	require.NoError(t, err)

	out, stderr, err := runStdout(t, "device", "accept", pairingCode, "-o", "json")
	require.NoError(t, err)
	assert.Contains(t, stderr, "web01 (", "the description stays on stderr")

	assert.JSONEq(t, `{"uid":"`+pairedUID+`","name":"web01","namespace":"acme","tenant":"`+acmeTenant+`","owner_id":"owner-id"}`, out)

	_, err = run(t, "device", "accept", pairingCode, "-o", "yaml")
	require.ErrorIs(t, err, errOnlyJSONOutput)
}
