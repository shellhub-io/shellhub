package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

func plaintextFor(b byte) string { return fmt.Sprintf("provisioning-key-%02x", b) }
func digest(b byte) string       { return hashProvisioningKey(plaintextFor(b)) }
func macFor(b byte) string       { return fmt.Sprintf("aa:bb:cc:dd:ee:%02x", b) }

type enrollmentE2E struct {
	clock    *clock.Fixed
	svc      *APIService
	st       store.Store
	db       *bun.DB
	tenantID string
}

func setupEnrollmentE2E(t *testing.T) *enrollmentE2E {
	t.Helper()

	return setupEnrollmentE2EWith(t)
}

func setupEnrollmentE2EWith(t *testing.T, options ...Option) *enrollmentE2E {
	t.Helper()
	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()

	provider.Clock().Set(now)

	tenantID := createOwnedNamespace(t, st, "owner", "e2e")

	svc := NewService(st, privateKey, publicKey, storecache.NewNullCache(), append([]Option{
		WithEnrollmentWebhookCIDRs(ParseEnrollmentWebhookCIDRs("127.0.0.0/8,::1/128")), WithClock(provider.Clock()), WithIssuer("https://shellhub.example.com"),
	}, options...)...)

	return &enrollmentE2E{clock: provider.Clock(), svc: svc, st: st, db: provider.DB(), tenantID: tenantID}
}

func createOwnedNamespace(t *testing.T, st store.Store, username, namespace string) string {
	t.Helper()
	ctx := context.Background()

	owner, err := st.UserCreate(ctx, &models.User{
		Origin:        models.UserOriginLocal,
		Status:        models.UserStatusConfirmed,
		MaxNamespaces: -1,
		Name:          username, Email: username + "@example.com", Username: username,
		Password: models.UserPassword{Hash: "hash"},
	})
	require.NoError(t, err)

	tenantID, err := st.NamespaceCreate(ctx, &models.Namespace{
		Name:       namespace,
		Owner:      owner,
		MaxDevices: -1,
		Members:    []models.Member{{ID: owner, Role: authorizer.RoleOwner}},
		Settings:   &models.NamespaceSettings{},
	})
	require.NoError(t, err)

	return tenantID
}

func setupLegacyEnrollmentE2E(t *testing.T) *enrollmentE2E {
	t.Helper()

	e := setupEnrollmentE2E(t)
	e.legacy(t)

	return e
}

func (e *enrollmentE2E) provisioningKey(t *testing.T, digest, name string, mode models.ProvisioningKeyMode, keyType models.ProvisioningKeyType, opts func(*models.ProvisioningKey)) {
	t.Helper()
	key := &models.ProvisioningKey{
		ID:       digest,
		Name:     name,
		TenantID: e.tenantID,
		Mode:     mode,
		Type:     keyType,
		Reusable: true,
		Tags:     []string{},

		ReplaceOfflineDevices: true,
	}
	if opts != nil {
		opts(key)
	}
	_, err := e.st.ProvisioningKeyCreate(context.Background(), key)
	require.NoError(t, err)
}

func (e *enrollmentE2E) enroll(t *testing.T, mac, provisioningKey string) string {
	t.Helper()

	return e.enrollWithPublicKey(t, mac, "pk-"+mac, provisioningKey)
}

func (e *enrollmentE2E) enrollWithPublicKey(t *testing.T, mac, publicKey, provisioningKey string) string {
	t.Helper()

	return e.enrollAs(t, "host-"+mac, mac, publicKey, provisioningKey)
}

func (e *enrollmentE2E) enrollAs(t *testing.T, hostname, mac, publicKey, provisioningKey string) string {
	t.Helper()
	req := requests.DeviceAuth{
		TenantID:  e.tenantID,
		Hostname:  hostname,
		Identity:  &requests.DeviceIdentity{MAC: mac},
		Info:      &requests.DeviceInfo{ID: "debian", PrettyName: "Debian", Version: "v0.1.0", Arch: "amd64", Platform: "docker"},
		PublicKey: publicKey,
	}
	if provisioningKey != "" {
		req.ProvisioningKey = provisioningKey
	}

	res, err := e.svc.AuthDevice(context.Background(), req, "203.0.113.7", "")
	require.NoError(t, err)

	return res.UID
}

func (e *enrollmentE2E) enrollDeferred(t *testing.T, keyByte byte, opts ...func(*models.ProvisioningKey)) (string, string) {
	t.Helper()
	var callbackURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			CallbackURL string `json:"callback_url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		callbackURL = payload.CallbackURL
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"decision": "defer"}))
	}))
	defer srv.Close()

	e.provisioningKey(t, digest(keyByte), fmt.Sprintf("webhook-%02x", keyByte), models.ProvisioningKeyModeWebhook, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.WebhookURL = srv.URL
		k.WebhookSecret = "s3cr3t"
		clearSecret(k)
		for _, opt := range opts {
			opt(k)
		}
	})

	uid := e.enroll(t, macFor(keyByte), plaintextFor(keyByte))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
	require.NotEmpty(t, callbackURL)

	return uid, callbackURL[strings.LastIndex(callbackURL, "/")+1:]
}

func (e *enrollmentE2E) status(t *testing.T, uid string) models.DeviceStatus {
	t.Helper()
	device, err := e.st.DeviceResolve(context.Background(), scope.NewUnbounded("test: exercising the query itself, not its namespace bound"), store.DeviceUIDResolver, uid)
	require.NoError(t, err)

	return device.Status
}

func (e *enrollmentE2E) usedTimes(t *testing.T, keyDigest string) int {
	t.Helper()
	key, err := e.st.ProvisioningKeyResolve(context.Background(), scope.MustBounded(e.tenantID), store.ProvisioningKeyIDResolver, keyDigest)
	require.NoError(t, err)

	return key.UsedTimes
}

func clearSecret(k *models.ProvisioningKey) { k.KeyEncrypted, k.KeyHint = "", "" }

func usageLimitOne(k *models.ProvisioningKey) { k.UsageLimit = 1 }

func (e *enrollmentE2E) events(t *testing.T, keyName string) []models.ProvisioningKeyEvent {
	t.Helper()
	key, err := e.st.ProvisioningKeyResolve(context.Background(), scope.MustBounded(e.tenantID), store.ProvisioningKeyNameResolver, keyName)
	require.NoError(t, err)

	events, _, err := e.svc.ListProvisioningKeyEvents(context.Background(), &requests.ListProvisioningKeyEvents{
		TenantID: e.tenantID,
		ID:       key.ID,
		Page:     1, PerPage: 100,
		By: "created_at", Order: query.OrderDesc,
	})
	require.NoError(t, err)

	return events
}

func (e *enrollmentE2E) pendingCount(t *testing.T) int64 {
	t.Helper()
	_, count, err := e.svc.ListDevices(context.Background(), scope.MustBounded(e.tenantID), &requests.DeviceList{
		TenantID:     e.tenantID,
		DeviceStatus: models.DeviceStatusPending,
		Page:         1, PerPage: 100,
	})
	require.NoError(t, err)

	return count
}

func (e *enrollmentE2E) deviceCounts(t *testing.T) models.Namespace {
	t.Helper()
	ns, err := e.st.NamespaceResolve(context.Background(), store.NamespaceTenantIDResolver, e.tenantID)
	require.NoError(t, err)

	return *ns
}

// TestEnrollmentE2E_LegacyKeyless is the compatibility gate: a device that presents only the tenant ID
// (no provisioning key) — like a 40k field fleet — resolves the legacy manual key, lands pending, is
// listable via ?status=pending, and is accepted through the canonical status endpoint.
func TestEnrollmentE2E_LegacyKeyless(t *testing.T) {
	t.Parallel()
	e := setupLegacyEnrollmentE2E(t)

	uid := e.enroll(t, "aa:bb:cc:dd:ee:01", "")

	require.Equal(t, models.DeviceStatusPending, e.status(t, uid), "keyless device must land pending")
	require.Equal(t, int64(1), e.pendingCount(t), "device must be listable via ?status=pending")

	events := e.events(t, "legacy")
	require.Len(t, events, 1)
	require.Equal(t, uid, events[0].DeviceUID)
	require.Equal(t, models.DeviceStatusPending, events[0].DeviceStatus)

	require.NoError(t, e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
		TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusAccepted),
	}))

	require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
	require.Equal(t, int64(0), e.pendingCount(t), "device must leave the pending queue once accepted")

	require.Equal(t, models.DeviceStatusAccepted, e.events(t, "legacy")[0].DeviceStatus)
}

// TestEnrollmentE2E_Modes covers the per-key policy outcomes end to end.
func TestEnrollmentE2E_Modes(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	t.Run("automatic accepts on enrollment", func(t *testing.T) {
		e.provisioningKey(t, digest(0x01), "auto", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.KeyEncrypted, k.KeyHint = "", ""
		})
		uid := e.enroll(t, "aa:bb:cc:dd:ee:10", plaintextFor(0x01))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))

		evs := e.events(t, "auto")
		require.Len(t, evs, 1)
		require.Equal(t, models.DeviceStatusAccepted, evs[0].DecidedStatus)
		require.NotNil(t, evs[0].DecidedAt)
	})

	t.Run("manual key lands pending", func(t *testing.T) {
		e.provisioningKey(t, digest(0x02), "manual", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.KeyEncrypted, k.KeyHint = "", ""
		})
		uid := e.enroll(t, "aa:bb:cc:dd:ee:20", plaintextFor(0x02))
		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
	})

	t.Run("allowlist accepts a listed identity and rejects others", func(t *testing.T) {
		e.provisioningKey(t, digest(0x03), "allow", models.ProvisioningKeyModeAllowlist, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.AllowedIdentities = []string{"aa:bb:cc:dd:ee:31"}
			k.KeyEncrypted, k.KeyHint = "", ""
		})
		accepted := e.enroll(t, "aa:bb:cc:dd:ee:31", plaintextFor(0x03))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, accepted))

		rejected := e.enroll(t, "aa:bb:cc:dd:ee:32", plaintextFor(0x03))
		require.Equal(t, models.DeviceStatusRejected, e.status(t, rejected))

		decisions := map[string]models.DeviceStatus{}
		for _, ev := range e.events(t, "allow") {
			decisions[ev.DeviceUID] = ev.DecidedStatus
		}
		require.Equal(t, models.DeviceStatusAccepted, decisions[accepted])
		require.Equal(t, models.DeviceStatusRejected, decisions[rejected])
	})

	t.Run("the auth response carries the device status", func(t *testing.T) {
		e.provisioningKey(t, digest(0x04), "auto-status", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)
		res, err := e.svc.AuthDevice(context.Background(), requests.DeviceAuth{
			TenantID:        e.tenantID,
			Hostname:        "host-status",
			Identity:        &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:44"},
			Info:            &requests.DeviceInfo{ID: "debian", PrettyName: "Debian", Version: "v0.1.0", Arch: "amd64", Platform: "docker"},
			PublicKey:       "pk-status",
			ProvisioningKey: plaintextFor(0x04),
		}, "203.0.113.7", "")

		require.NoError(t, err)
		require.Equal(t, models.DeviceStatusAccepted, res.Status)
	})
}

// TestEnrollmentE2E_ReregisterAndReaccept covers the re-registration (policy re-runs), reconnect
// (policy does not re-run), and re-accept (an automated reject is recoverable) semantics.
func TestEnrollmentE2E_ReregisterAndReaccept(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	t.Run("re-registration re-runs the policy and consumes another use", func(t *testing.T) {
		e.provisioningKey(t, digest(0x40), "auto", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

		uid := e.enroll(t, "aa:bb:cc:dd:ee:40", plaintextFor(0x40))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
		require.Equal(t, 1, e.usedTimes(t, digest(0x40)))

		require.NoError(t, e.svc.DeleteDevice(context.Background(), models.UID(uid), e.tenantID))

		uid2 := e.enroll(t, "aa:bb:cc:dd:ee:40", plaintextFor(0x40))
		require.Equal(t, uid, uid2)
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid2))
		require.Equal(t, 2, e.usedTimes(t, digest(0x40)))

		counts := e.deviceCounts(t)
		require.Equal(t, int64(1), counts.DevicesAcceptedCount)
		require.Equal(t, int64(0), counts.DevicesPendingCount)
		require.Equal(t, int64(0), counts.DevicesRemovedCount)
	})

	t.Run("a plain reconnect does not re-run the policy", func(t *testing.T) {
		e.provisioningKey(t, digest(0x41), "auto2", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

		uid := e.enroll(t, "aa:bb:cc:dd:ee:41", plaintextFor(0x41))
		require.Equal(t, 1, e.usedTimes(t, digest(0x41)))

		e.enroll(t, "aa:bb:cc:dd:ee:41", plaintextFor(0x41))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
		require.Equal(t, 1, e.usedTimes(t, digest(0x41)), "reconnect must not re-run the policy or consume a use")
	})

	t.Run("an auto-rejected device can be manually re-accepted", func(t *testing.T) {
		e.provisioningKey(t, digest(0x42), "allow", models.ProvisioningKeyModeAllowlist, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.AllowedIdentities = []string{"aa:bb:cc:dd:ee:99"}
			clearSecret(k)
		})

		uid := e.enroll(t, "aa:bb:cc:dd:ee:42", plaintextFor(0x42))
		require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))

		require.NoError(t, e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
			TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusAccepted),
		}))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
	})
}

// TestEnrollmentE2E_WebhookDeferCallback covers the async path: the integrator answers "defer", the
// device lands pending, and the emitted callback URL is redeemed later (no API key) to accept it.
func TestEnrollmentE2E_WebhookDeferCallback(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	var callbackURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			CallbackURL string `json:"callback_url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		callbackURL = payload.CallbackURL
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"decision": "defer"}))
	}))
	defer srv.Close()

	e.provisioningKey(t, digest(0x50), "webhook", models.ProvisioningKeyModeWebhook, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.WebhookURL = srv.URL
		k.WebhookSecret = "s3cr3t"
		clearSecret(k)
	})

	uid := e.enroll(t, "aa:bb:cc:dd:ee:50", plaintextFor(0x50))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid), "defer lands the device pending")
	require.True(t, strings.HasPrefix(callbackURL, "https://shellhub.example.com/api/devices/enroll/callback/"), "the callback URL is under the public URL: %s", callbackURL)

	token := callbackURL[strings.LastIndex(callbackURL, "/")+1:]

	t.Run("a garbage token is unauthorized", func(t *testing.T) {
		err := e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: "garbage", Decision: "accept"})
		require.Error(t, err)
		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
	})

	t.Run("the real token redeems the deferred decision", func(t *testing.T) {
		require.NoError(t, e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: "accept"}))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
	})
}

// TestEnrollmentE2E_CallbackSingleUse proves the callback token is single-use: once redeemed, replaying
// the same URL is refused even for a decision the device state would otherwise still allow (rejected ->
// accepted), closing the accept<->reject flip a still-valid token would enable.
func TestEnrollmentE2E_CallbackSingleUse(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)

	var callbackURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			CallbackURL string `json:"callback_url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		callbackURL = payload.CallbackURL
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"decision": "defer"}))
	}))
	defer srv.Close()

	e.provisioningKey(t, digest(0x60), "webhook", models.ProvisioningKeyModeWebhook, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.WebhookURL = srv.URL
		k.WebhookSecret = "s3cr3t"
		clearSecret(k)
	})

	uid := e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
	require.NotEmpty(t, callbackURL)
	token := callbackURL[strings.LastIndex(callbackURL, "/")+1:]

	require.NoError(t, e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: "reject"}))
	require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))

	err := e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: "accept"})
	require.Error(t, err)
	require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))
}

func TestEnrollmentE2E_CallbackDecidesPendingOnly(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)
	ctx := context.Background()

	setStatus := func(t *testing.T, uid string, status models.DeviceStatus) {
		t.Helper()
		require.NoError(t, e.svc.UpdateDeviceStatus(ctx, &requests.DeviceUpdateStatus{TenantID: e.tenantID, UID: uid, Status: string(status)}))
	}

	t.Run("an accept does not overturn an admin reject", func(t *testing.T) {
		uid, token := e.enrollDeferred(t, 0x70)
		setStatus(t, uid, models.DeviceStatusRejected)

		err := e.svc.ResolveEnrollmentCallback(ctx, &requests.EnrollmentCallback{Token: token, Decision: "accept"})
		require.ErrorIs(t, err, ErrDeviceNotPending)
		require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))

		err = e.svc.ResolveEnrollmentCallback(ctx, &requests.EnrollmentCallback{Token: token, Decision: "accept"})
		require.ErrorIs(t, err, ErrAuthUnathorized, "a refused callback spends its token")
	})

	t.Run("an accept does not bring back a device an admin removed", func(t *testing.T) {
		uid, token := e.enrollDeferred(t, 0x71)
		setStatus(t, uid, models.DeviceStatusAccepted)
		require.NoError(t, e.svc.DeleteDevice(ctx, models.UID(uid), e.tenantID))
		require.Equal(t, models.DeviceStatusRemoved, e.status(t, uid))

		err := e.svc.ResolveEnrollmentCallback(ctx, &requests.EnrollmentCallback{Token: token, Decision: "accept"})
		require.ErrorIs(t, err, ErrDeviceNotPending)
		require.Equal(t, models.DeviceStatusRemoved, e.status(t, uid))
	})

	for _, tc := range []struct {
		name     string
		keyByte  byte
		opts     []func(*models.ProvisioningKey)
		admin    models.DeviceStatus
		decision string
	}{
		{name: "a reject does not overturn an admin accept", keyByte: 0x72, admin: models.DeviceStatusAccepted, decision: "reject"},
		{name: "a reject does not repeat an admin reject", keyByte: 0x73, admin: models.DeviceStatusRejected, decision: "reject"},
		{name: "an accept does not repeat an admin accept that spent the key's last use", keyByte: 0x74, opts: []func(*models.ProvisioningKey){usageLimitOne}, admin: models.DeviceStatusAccepted, decision: "accept"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uid, token := e.enrollDeferred(t, tc.keyByte, tc.opts...)
			setStatus(t, uid, tc.admin)

			err := e.svc.ResolveEnrollmentCallback(ctx, &requests.EnrollmentCallback{Token: token, Decision: tc.decision})
			require.ErrorIs(t, err, ErrDeviceNotPending)
			require.Equal(t, tc.admin, e.status(t, uid))
		})
	}
}

func TestEnrollmentE2E_UpdateDeviceStatusRequirePending(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)
	ctx := context.Background()

	for _, tc := range []struct {
		keyByte   byte
		current   models.DeviceStatus
		requested models.DeviceStatus
	}{
		{keyByte: 0x75, current: models.DeviceStatusRejected, requested: models.DeviceStatusAccepted},
		{keyByte: 0x76, current: models.DeviceStatusRejected, requested: models.DeviceStatusRejected},
		{keyByte: 0x77, current: models.DeviceStatusAccepted, requested: models.DeviceStatusRejected},
	} {
		t.Run(string(tc.requested)+" request on a "+string(tc.current)+" device", func(t *testing.T) {
			uid, _ := e.enrollDeferred(t, tc.keyByte)
			require.NoError(t, e.svc.UpdateDeviceStatus(ctx, &requests.DeviceUpdateStatus{TenantID: e.tenantID, UID: uid, Status: string(tc.current)}))

			err := e.svc.UpdateDeviceStatus(ctx, &requests.DeviceUpdateStatus{TenantID: e.tenantID, UID: uid, Status: string(tc.requested), RequirePending: true})
			require.ErrorIs(t, err, ErrDeviceNotPending)
			require.Equal(t, tc.current, e.status(t, uid))
		})
	}
}

// TestEnrollmentE2E_CallbackHonorsKeyState proves the deferred-callback accept path mirrors the
// synchronous accept: it spends a use against the key's limit and refuses once the key is no longer
// valid, so an outstanding token can't bypass the usage cap or accept with a key revoked after mint.
func TestEnrollmentE2E_CallbackHonorsKeyState(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	t.Run("the callback accept spends a use against the key limit", func(t *testing.T) {
		uid, token := e.enrollDeferred(t, 0x62, usageLimitOne)

		require.NoError(t, e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: "accept"}))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
		require.Equal(t, 1, e.usedTimes(t, digest(0x62)), "a deferred accept must consume a use, like the synchronous path")
	})

	t.Run("a key revoked after the token is minted can't accept via callback", func(t *testing.T) {
		uid, token := e.enrollDeferred(t, 0x63, usageLimitOne)

		key, err := e.st.ProvisioningKeyResolve(context.Background(), scope.MustBounded(e.tenantID), store.ProvisioningKeyIDResolver, digest(0x63))
		require.NoError(t, err)
		key.Revoked = true
		require.NoError(t, e.st.ProvisioningKeyUpdate(context.Background(), key))

		err = e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: "accept"})
		require.Error(t, err, "a callback must not accept with a key revoked after the token was minted")
		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
		require.Equal(t, 0, e.usedTimes(t, digest(0x63)), "a refused accept must not consume a use")
	})

	for _, tc := range []struct {
		decision     string
		webhook, own byte
	}{
		{decision: "accept", webhook: 0x64, own: 0x65},
		{decision: "reject", webhook: 0x66, own: 0x67},
	} {
		t.Run("a device that moved to another key can't be decided via the old key's callback: "+tc.decision, func(t *testing.T) {
			uid, token := e.enrollDeferred(t, tc.webhook, usageLimitOne)

			e.provisioningKey(t, digest(tc.own), "manual-review-"+tc.decision, models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, clearSecret)
			e.enroll(t, macFor(tc.webhook), plaintextFor(tc.own))
			require.Equal(t, digest(tc.own), e.device(t, uid).ProvisioningKeyID)

			err := e.svc.ResolveEnrollmentCallback(context.Background(), &requests.EnrollmentCallback{Token: token, Decision: tc.decision})
			require.ErrorIs(t, err, ErrProvisioningKeyForbidden, "the %s of a key the device no longer enrolls with must not decide it", tc.decision)
			require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
		})
	}
}

// TestEnrollmentE2E_ReconcilePending covers the reconcile path: a webhook device that landed pending
// (integrator deferred) is re-evaluated on the agent's later AuthDevice, throttled by
// EnrollmentReconcileInterval, and accepted once the integrator recovers — without a callback or a
// restart.
func TestEnrollmentE2E_ReconcilePending(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	base := now

	decision := "defer"
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"decision": decision}))
	}))
	defer srv.Close()

	e.provisioningKey(t, digest(0x60), "webhook", models.ProvisioningKeyModeWebhook, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.WebhookURL = srv.URL
		k.WebhookSecret = "s3cr3t"
		clearSecret(k)
	})

	uid := e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid), "defer lands the device pending")
	require.Equal(t, 1, hits)

	e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
	require.Equal(t, 2, hits)
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid))

	e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
	require.Equal(t, 2, hits, "a re-auth within the throttle window must not re-evaluate")
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid))

	decision = "accept"
	e.clock.Set(base.Add(models.EnrollmentReconcileInterval + time.Minute))
	e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
	require.Equal(t, 3, hits, "past the window the integrator is consulted again")
	require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid), "a recovered integrator resolves the device")
	require.Equal(t, 1, e.usedTimes(t, digest(0x60)), "the reconciled accept consumes one key use")

	require.Len(t, e.events(t, "webhook"), 1, "reconcile must not append history events")

	t.Run("a terminal device is never reconciled", func(t *testing.T) {
		e.clock.Set(base.Add(10 * models.EnrollmentReconcileInterval))
		e.enroll(t, "aa:bb:cc:dd:ee:60", plaintextFor(0x60))
		require.Equal(t, 3, hits, "an accepted device must not re-consult the integrator")
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
	})
}

// TestEnrollmentE2E_ReconcileSkipsInvalidKey proves reconcile respects the key's validity: a device
// left pending is not accepted on a later phone-home once its key has been revoked, matching the
// guarantee a fresh enrollment already has.
func TestEnrollmentE2E_ReconcileSkipsInvalidKey(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)

	base := now

	decision := "defer"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"decision": decision}))
	}))
	defer srv.Close()

	e.provisioningKey(t, digest(0x61), "webhook-revoked", models.ProvisioningKeyModeWebhook, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.WebhookURL = srv.URL
		k.WebhookSecret = "s3cr3t"
		clearSecret(k)
	})

	uid := e.enroll(t, "aa:bb:cc:dd:ee:61", plaintextFor(0x61))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid), "defer lands the device pending")

	key, err := e.st.ProvisioningKeyResolve(context.Background(), scope.MustBounded(e.tenantID), store.ProvisioningKeyIDResolver, digest(0x61))
	require.NoError(t, err)
	key.Revoked = true
	require.NoError(t, e.st.ProvisioningKeyUpdate(context.Background(), key))

	decision = "accept"
	e.clock.Set(base.Add(models.EnrollmentReconcileInterval + time.Minute))
	e.enroll(t, "aa:bb:cc:dd:ee:61", plaintextFor(0x61))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid), "a revoked key must not reconcile a pending device to accepted")
}

// TestEnrollmentE2E_UsageLimitUnderConcurrency proves the usage limit holds when enrollments race: with
// a single-use key, many devices enrolling at once must yield exactly one accept, never more. A racer
// ends in one of three valid states: accepted (won the slot), pending (passed the stale pre-check but
// lost the reserve), or auth-invalid (the key was already exhausted when it resolved). The accept
// reserves a use against the atomic, limit-guarded counter first, so the counter — not the racy pre-
// check — decides who gets the slot, and it can never land past the limit.
func TestEnrollmentE2E_UsageLimitUnderConcurrency(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)
	e.provisioningKey(t, digest(0x80), "single-use", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		k.UsageLimit = 1
		clearSecret(k)
	})

	const racers = 8
	start := make(chan struct{})
	uids := make([]string, racers)
	errs := make([]error, racers)

	var wg sync.WaitGroup
	for i := range racers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := requests.DeviceAuth{
				TenantID:        e.tenantID,
				Hostname:        fmt.Sprintf("racer-%02d", i),
				Identity:        &requests.DeviceIdentity{MAC: fmt.Sprintf("aa:bb:cc:dd:80:%02x", i)},
				Info:            &requests.DeviceInfo{ID: "debian", PrettyName: "Debian", Version: "v0.1.0", Arch: "amd64", Platform: "docker"},
				PublicKey:       fmt.Sprintf("pk-80-%02d", i),
				ProvisioningKey: plaintextFor(0x80),
			}

			<-start // release all racers together to maximize the overlap on the last slot
			res, err := e.svc.AuthDevice(context.Background(), req, "203.0.113.7", "")
			if errs[i] = err; err == nil {
				uids[i] = res.UID
			}
		}(i)
	}
	close(start)
	wg.Wait()

	accepted := 0
	for i := range racers {
		if errs[i] != nil {
			require.ErrorContains(t, errs[i], "auth invalid")

			continue
		}
		if e.status(t, uids[i]) == models.DeviceStatusAccepted {
			accepted++
		}
	}

	require.Equal(t, 1, accepted, "a single-use key must accept exactly one racing device")
	require.Equal(t, 1, e.usedTimes(t, digest(0x80)), "the key's usage counter must land at its limit, not past it")
}

// TestEnrollmentE2E_HistoryCredential covers the history enrichment: the enrollment captures the
// device's public key, exposes it and (for a real key) its fingerprint, and live-joins the decision
// time (device status_updated_at) distinct from the immutable enrollment time.
func TestEnrollmentE2E_HistoryCredential(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)
	e.provisioningKey(t, digest(0x70), "man", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, clearSecret)

	base := now

	uid := e.enroll(t, "aa:bb:cc:dd:ee:70", plaintextFor(0x70))
	require.Equal(t, models.DeviceStatusPending, e.status(t, uid))

	evs := e.events(t, "man")
	require.Len(t, evs, 1)
	require.Equal(t, "pk-aa:bb:cc:dd:ee:70", evs[0].PublicKey, "the enrollment key is captured")
	require.Empty(t, evs[0].Fingerprint)
	require.Empty(t, evs[0].DecidedStatus)
	require.Nil(t, evs[0].DecidedAt)
	enrolledAt := evs[0].Timestamp

	e.clock.Set(base.Add(time.Hour))
	require.NoError(t, e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
		TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusAccepted),
	}))

	evs = e.events(t, "man")
	require.Len(t, evs, 1, "accept does not add a history row")
	require.Equal(t, enrolledAt, evs[0].Timestamp, "the enrollment time stays fixed")
	require.Equal(t, models.DeviceStatusAccepted, evs[0].DecidedStatus, "the outcome is frozen on the event")
	require.NotNil(t, evs[0].DecidedAt)
	require.True(t, evs[0].DecidedAt.After(enrolledAt), "the decision time is the accept moment, after enrollment")

	require.NoError(t, e.svc.DeleteDevice(context.Background(), models.UID(uid), e.tenantID))

	evs = e.events(t, "man")
	require.Len(t, evs, 1)
	require.Equal(t, models.DeviceStatusAccepted, evs[0].DecidedStatus, "the decision survives device removal")
	require.NotNil(t, evs[0].DecidedAt)
}

// TestEnrollmentE2E_HistoryCurrent covers the re-registration case: a device removed and re-enrolled
// with the same identity keeps one device row but gains a second event, and only the newest event is
// current (owns the live status/decision) so the older one doesn't borrow it.
func TestEnrollmentE2E_HistoryCurrent(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)
	e.provisioningKey(t, digest(0x80), "man2", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, clearSecret)

	base := now

	accept := func(uid string) {
		require.NoError(t, e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
			TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusAccepted),
		}))
	}

	uid := e.enroll(t, "aa:bb:cc:dd:ee:80", plaintextFor(0x80))
	e.clock.Set(base.Add(time.Hour))
	accept(uid)
	firstDecidedAt := e.clock.Now()
	require.NoError(t, e.svc.DeleteDevice(context.Background(), models.UID(uid), e.tenantID))

	e.clock.Set(base.Add(3 * time.Hour))
	uid2 := e.enroll(t, "aa:bb:cc:dd:ee:80", plaintextFor(0x80))
	require.Equal(t, uid, uid2, "the same identity re-enrolls as the same device")
	e.clock.Set(base.Add(4 * time.Hour))
	accept(uid2)
	secondDecidedAt := e.clock.Now()

	evs := e.events(t, "man2")
	require.Len(t, evs, 2, "re-enrollment adds a second event for the same device")

	newer, older := evs[0], evs[1]
	if older.Timestamp.After(newer.Timestamp) {
		newer, older = older, newer
	}
	require.True(t, newer.IsCurrent, "the newest event owns the live accept/reject action")
	require.False(t, older.IsCurrent, "the older event is historical, not current")

	require.Equal(t, models.DeviceStatusAccepted, older.DecidedStatus)
	require.Equal(t, models.DeviceStatusAccepted, newer.DecidedStatus)
	require.NotNil(t, older.DecidedAt)
	require.NotNil(t, newer.DecidedAt)
	require.WithinDuration(t, firstDecidedAt, *older.DecidedAt, time.Second, "older event keeps the first accept time")
	require.WithinDuration(t, secondDecidedAt, *newer.DecidedAt, time.Second, "newer event keeps the second accept time")
}

// TestEnrollmentE2E_AcceptSpendsAUse covers the accepts a person makes: a use is spent when the
// device is admitted, not when it registers, and a key at its limit refuses the accept instead of
// admitting past the cap.
func TestEnrollmentE2E_AcceptSpendsAUse(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	accept := func(uid string) error {
		return e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
			TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusAccepted),
		})
	}

	t.Run("manual review spends a use per accept and stops at the limit", func(t *testing.T) {
		e.provisioningKey(t, digest(0x90), "manual-capped", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.UsageLimit = 1
			clearSecret(k)
		})

		first := e.enroll(t, "aa:bb:cc:dd:90:01", plaintextFor(0x90))
		second := e.enroll(t, "aa:bb:cc:dd:90:02", plaintextFor(0x90))
		require.Equal(t, models.DeviceStatusPending, e.status(t, first))
		require.Equal(t, models.DeviceStatusPending, e.status(t, second))
		require.Equal(t, 0, e.usedTimes(t, digest(0x90)), "a device waiting on a decision has spent nothing")

		require.NoError(t, accept(first))
		require.Equal(t, 1, e.usedTimes(t, digest(0x90)))

		require.ErrorIs(t, accept(second), ErrProvisioningKeyExhausted)
		require.Equal(t, models.DeviceStatusPending, e.status(t, second), "a refused accept leaves the device in the queue")
		require.Equal(t, 1, e.usedTimes(t, digest(0x90)), "a refused accept spends nothing")
	})

	t.Run("accepting a rejected device spends a use", func(t *testing.T) {
		e.provisioningKey(t, digest(0x91), "allow-capped", models.ProvisioningKeyModeAllowlist, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			k.AllowedIdentities = []string{"aa:bb:cc:dd:91:ff"}
			clearSecret(k)
		})

		uid := e.enroll(t, "aa:bb:cc:dd:91:01", plaintextFor(0x91))
		require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))
		require.Equal(t, 0, e.usedTimes(t, digest(0x91)))

		require.NoError(t, accept(uid))
		require.Equal(t, 1, e.usedTimes(t, digest(0x91)))
	})
}

func TestEnrollmentE2E_AutomaticKeyDoesNotMergeAwayAConnectedTwin(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)
	const mac = "aa:bb:cc:dd:ee:70"

	e.provisioningKey(t, digest(0x70), "auto-twin", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

	first := e.enrollAs(t, "first-box", mac, "pk-first", plaintextFor(0x70))
	require.Equal(t, models.DeviceStatusAccepted, e.status(t, first))
	e.connect(t, first)

	second := e.enrollAs(t, "second-box", mac, "pk-second", plaintextFor(0x70))
	require.Equal(t, models.DeviceStatusPending, e.status(t, second), "a connected twin keeps the device; the newcomer waits")
	require.Equal(t, models.DeviceStatusAccepted, e.status(t, first))
	require.Equal(t, "first-box", e.device(t, first).Name, "the connected twin keeps its name")
	require.Equal(t, 1, e.usedTimes(t, digest(0x70)), "a refused merge spends no key use")

	t.Run("both agents keep authenticating and nothing flips", func(t *testing.T) {
		for range 3 {
			e.clock.Advance(models.EnrollmentReconcileInterval + time.Second)
			e.connect(t, first)
			e.enrollAs(t, "first-box", mac, "pk-first", plaintextFor(0x70))
			e.enrollAs(t, "second-box", mac, "pk-second", plaintextFor(0x70))
		}

		require.Equal(t, models.DeviceStatusAccepted, e.status(t, first))
		require.Equal(t, models.DeviceStatusPending, e.status(t, second))
	})
}

func TestEnrollmentE2E_AMergeOnAuthenticationKeepsTheOldName(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	e.provisioningKey(t, digest(0x76), "auto-names", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

	t.Run("a new enrollment answers with the name it took over", func(t *testing.T) {
		const mac = "aa:bb:cc:dd:ee:76"
		old := e.enrollAs(t, "field-box", mac, "pk-old", plaintextFor(0x76))
		e.disconnect(t, old)

		res, err := e.svc.AuthDevice(context.Background(), requests.DeviceAuth{
			TenantID:        e.tenantID,
			Hostname:        "fresh-image",
			Identity:        &requests.DeviceIdentity{MAC: mac},
			PublicKey:       "pk-new",
			ProvisioningKey: plaintextFor(0x76),
		}, "", "")

		require.NoError(t, err)

		require.Equal(t, models.DeviceStatusAccepted, res.Status)
		require.Equal(t, "field-box", res.Name)
		require.Equal(t, "field-box", e.device(t, res.UID).Name)
	})

	t.Run("a revived device keeps the name it took over", func(t *testing.T) {
		const mac = "aa:bb:cc:dd:ee:77"
		revived := e.enrollAs(t, "box-a", mac, "pk-a", plaintextFor(0x76))
		require.NoError(t, e.svc.DeleteDevice(context.Background(), models.UID(revived), e.tenantID))

		twin := e.enrollAs(t, "box-b", mac, "pk-b", plaintextFor(0x76))
		require.Equal(t, models.DeviceStatusAccepted, e.status(t, twin))
		e.disconnect(t, twin)

		e.enrollAs(t, "box-a", mac, "pk-a", plaintextFor(0x76))

		require.Equal(t, models.DeviceStatusAccepted, e.status(t, revived))
		require.Equal(t, "box-b", e.device(t, revived).Name)
	})
}

func TestEnrollmentE2E_PresentedKeyDecidesAPendingDevice(t *testing.T) { //nolint:tparallel // the subtests run in order against the one database this test sets up
	t.Parallel()
	e := setupEnrollmentE2E(t)

	e.provisioningKey(t, digest(0x71), "manual-first", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, clearSecret)
	e.provisioningKey(t, digest(0x72), "auto-presented", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

	t.Run("a valid key accepts a device left pending on a manual key", func(t *testing.T) {
		uid := e.enroll(t, "aa:bb:cc:dd:ee:72", plaintextFor(0x71))
		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))

		require.Equal(t, uid, e.enroll(t, "aa:bb:cc:dd:ee:72", plaintextFor(0x72)))

		require.Equal(t, models.DeviceStatusAccepted, e.status(t, uid))
		require.Equal(t, digest(0x72), e.device(t, uid).ProvisioningKeyID)
		require.Equal(t, 1, e.usedTimes(t, digest(0x72)))
		require.Len(t, e.events(t, "auto-presented"), 1)
	})

	t.Run("an unknown key is ignored", func(t *testing.T) {
		uid := e.enroll(t, "aa:bb:cc:dd:ee:73", plaintextFor(0x71))

		e.enroll(t, "aa:bb:cc:dd:ee:73", "provisioning-key-unknown")

		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
		require.Equal(t, digest(0x71), e.device(t, uid).ProvisioningKeyID)
	})

	t.Run("a revoked key is ignored", func(t *testing.T) {
		e.provisioningKey(t, digest(0x74), "auto-revoked", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
			clearSecret(k)
			k.Revoked = true
		})

		uid := e.enroll(t, "aa:bb:cc:dd:ee:74", plaintextFor(0x71))

		e.enroll(t, "aa:bb:cc:dd:ee:74", plaintextFor(0x74))

		require.Equal(t, models.DeviceStatusPending, e.status(t, uid))
		require.Equal(t, digest(0x71), e.device(t, uid).ProvisioningKeyID)
	})

	t.Run("a rejected device stays rejected", func(t *testing.T) {
		uid := e.enroll(t, "aa:bb:cc:dd:ee:75", plaintextFor(0x71))
		require.NoError(t, e.svc.UpdateDeviceStatus(context.Background(), &requests.DeviceUpdateStatus{
			TenantID: e.tenantID, UID: uid, Status: string(models.DeviceStatusRejected),
		}))

		e.enroll(t, "aa:bb:cc:dd:ee:75", plaintextFor(0x72))

		require.Equal(t, models.DeviceStatusRejected, e.status(t, uid))
	})
}

func TestEnrollmentE2E_AutomaticKeyMergesOnceTheTwinDisconnects(t *testing.T) {
	t.Parallel()
	e := setupEnrollmentE2E(t)
	const mac = "aa:bb:cc:dd:ee:71"

	e.provisioningKey(t, digest(0x71), "auto-reflash", models.ProvisioningKeyModeAutomatic, models.ProvisioningKeyTypeUser, clearSecret)

	old := e.enrollAs(t, "field-box", mac, "pk-old", plaintextFor(0x71))
	e.connect(t, old)
	reflashed := e.enrollAs(t, "fresh-image", mac, "pk-reflashed", plaintextFor(0x71))
	require.Equal(t, models.DeviceStatusPending, e.status(t, reflashed))

	e.disconnect(t, old)
	e.clock.Set(now.Add(models.EnrollmentReconcileInterval + time.Second))

	e.enrollAs(t, "fresh-image", mac, "pk-reflashed", plaintextFor(0x71))

	require.Equal(t, models.DeviceStatusAccepted, e.status(t, reflashed))
	require.Equal(t, "field-box", e.device(t, reflashed).Name, "the reflashed device takes over the old device's name")

	_, err := e.st.DeviceResolve(context.Background(), scope.MustBounded(e.tenantID), store.DeviceUIDResolver, old)
	require.ErrorIs(t, err, store.ErrNoDocuments)
}
