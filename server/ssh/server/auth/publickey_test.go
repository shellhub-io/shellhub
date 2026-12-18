package auth

import (
	"context"
	"net"
	"testing"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type remoteContext struct {
	*stubContext
}

func (*remoteContext) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 4444, Zone: ""}
}

func evaluatedLegacySession(t *testing.T, service *servicemocks.MockService) gliderssh.Context {
	t.Helper()

	service.EXPECT().
		LookupDevice(mock.Anything, "namespace", "device").
		Return(&models.Device{UID: "device-uid", Name: "device", TenantID: "tenant-id", Info: &models.DeviceInfo{Version: "latest"}}, nil). //nolint:exhaustruct // only the fields a key offer looks at
		Once()
	service.EXPECT().
		GetNamespaceWithoutMembers(mock.Anything, scope.MustBounded("tenant-id"), "tenant-id").
		Return(&models.Namespace{Name: "namespace", TenantID: "tenant-id", Settings: &models.NamespaceSettings{Legacy: true}}, nil). //nolint:exhaustruct // only the fields that make it a legacy namespace
		Once()

	ctx := &remoteContext{stubContext: newStubContext()}

	sess, err := session.NewSession(ctx, nil, service, nil, session.NewRegistry(), envs.Community, clock.New(), nil)
	require.NoError(t, err)
	require.NoError(t, sess.Evaluate(ctx))

	return ctx
}

func TestPublicKeyVerifiedRefusesAKeyTheOfferNoLongerAccepts(t *testing.T) {
	key := testKey(t)
	rule := &models.PublicKey{Fingerprint: gossh.FingerprintLegacyMD5(key)} //nolint:exhaustruct // the mocked service decides, the rule's content does not

	service := servicemocks.NewMockService(t)
	ctx := evaluatedLegacySession(t, service)

	renamed := false

	service.EXPECT().GetPublicKey(mock.Anything, rule.Fingerprint, "tenant-id").Return(rule, nil)
	service.EXPECT().EvaluateKeyUsername(mock.Anything, rule, "user").Return(true, nil)
	service.EXPECT().EvaluateKeyFilter(mock.Anything, rule, mock.Anything).
		RunAndReturn(func(context.Context, *models.PublicKey, models.UID) (bool, error) {
			return !renamed, nil
		})

	require.True(t, PublicKeyOffer(ctx, key), "the filter selects the device at the time the key is shown")

	renamed = true

	require.ErrorIs(t, PublicKeyVerified(ctx, key, gossh.KeyAlgoED25519), session.ErrEvaluatePublicKey,
		"the filter has stopped selecting the device by the time the client signs")
}
