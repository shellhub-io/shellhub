package services

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

type sshIdentityCapE2E struct {
	svc      *APIService
	db       *bun.DB
	advance  func(time.Duration)
	tenantID string
	ownerID  string
	memberID string
	apiKey   string
}

func setupSSHIdentityCapE2E(t *testing.T) *sshIdentityCapE2E {
	t.Helper()
	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()
	provider.Clock().Set(now)

	createUser := func(username string) string {
		id, err := st.UserCreate(ctx, &models.User{
			Origin:        models.UserOriginLocal,
			Status:        models.UserStatusConfirmed,
			MaxNamespaces: -1,
			UserData:      models.UserData{Name: username, Email: username + "@example.com", Username: username},
			Password:      models.UserPassword{Hash: "hash"},
		})
		require.NoError(t, err)

		return id
	}

	ownerID := createUser("owner")
	memberID := createUser("member")

	tenantID, err := st.NamespaceCreate(ctx, &models.Namespace{
		Name:       "cap",
		Owner:      ownerID,
		MaxDevices: -1,
		Members: []models.Member{
			{ID: ownerID, Role: authorizer.RoleOwner},
			{ID: memberID, Role: authorizer.RoleOperator},
		},
		Settings: &models.NamespaceSettings{},
	})
	require.NoError(t, err)

	_, err = st.APIKeyCreate(ctx, &models.APIKey{
		ID:        "33333333-3333-4333-3333-333333333333",
		Digest:    "digest",
		Name:      "ci",
		TenantID:  tenantID,
		Role:      authorizer.RoleOperator,
		CreatedAt: now,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	return &sshIdentityCapE2E{
		svc:      NewService(st, privateKey, publicKey, storecache.NewNullCache(), WithClock(provider.Clock())),
		db:       provider.DB(),
		advance:  func(d time.Duration) { provider.Clock().Set(provider.Clock().Now().Add(d)) },
		tenantID: tenantID,
		ownerID:  ownerID,
		memberID: memberID,
		apiKey:   "ci",
	}
}

func (e *sshIdentityCapE2E) enroll(t *testing.T, userID string, expiresIn *int) (*models.SSHIdentity, error) {
	t.Helper()

	data, _ := newTestPublicKey(t)

	return e.create(userID, data, expiresIn)
}

func (e *sshIdentityCapE2E) create(userID, data string, expiresIn *int) (*models.SSHIdentity, error) {
	return e.svc.CreateSSHIdentity(context.Background(), &requests.SSHIdentityCreate{
		TenantID:  e.tenantID,
		UserID:    userID,
		Data:      data,
		ExpiresIn: expiresIn,
	})
}

func (e *sshIdentityCapE2E) enrollForAPIKey(t *testing.T) (*models.SSHIdentity, error) {
	t.Helper()

	data, _ := newTestPublicKey(t)

	return e.svc.CreateAPIKeySSHIdentity(context.Background(), &requests.APIKeySSHIdentityCreate{
		KeyName:   e.apiKey,
		TenantID:  e.tenantID,
		Data:      data,
		SingleUse: true,
	})
}

func (e *sshIdentityCapE2E) fill(t *testing.T, userID string, n int, expiresIn *int) []*models.SSHIdentity {
	t.Helper()

	identities := make([]*models.SSHIdentity, 0, n)
	for range n {
		identity, err := e.enroll(t, userID, expiresIn)
		require.NoError(t, err)

		identities = append(identities, identity)
	}

	return identities
}

func (e *sshIdentityCapE2E) approve(t *testing.T, userID, fingerprint string, data []byte) error {
	t.Helper()

	redeem, err := e.confirm(t, userID, fingerprint, data)
	if err != nil {
		return err
	}

	return redeem()
}

func (e *sshIdentityCapE2E) confirm(t *testing.T, userID, fingerprint string, data []byte) (func() error, error) {
	t.Helper()
	ctx := context.Background()

	created, err := e.svc.CreateSSHApproval(ctx, &requests.SSHApprovalCreate{
		SessionUID:  "session",
		SSHID:       "user@cap.device@localhost",
		TenantID:    e.tenantID,
		DeviceUID:   "device",
		Username:    "root",
		IPAddress:   "127.0.0.1",
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: fingerprint,
		Data:        data,
	})
	require.NoError(t, err)

	confirmation, err := e.svc.ConfirmSSHApproval(ctx, userID, &requests.SSHApprovalConfirm{Code: created.Code})
	if err != nil {
		return nil, err
	}

	return func() error {
		return e.svc.RedeemSSHApproval(ctx, &requests.SSHApprovalRedeem{Code: created.Code, ConfirmationCode: confirmation})
	}, nil
}

func (e *sshIdentityCapE2E) rows(t *testing.T, userID string) int {
	t.Helper()

	var count int
	require.NoError(t, e.db.NewSelect().Table("ssh_identities").ColumnExpr("count(*)").
		Where("namespace_id = ?", e.tenantID).Where("user_id = ?", userID).Scan(context.Background(), &count))

	return count
}

func TestCreateSSHIdentityConcurrentCallsRespectTheCap(t *testing.T) {
	t.Parallel()

	e := setupSSHIdentityCapE2E(t)
	e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal-1, nil)

	const attempts = 16
	errs := make([]error, attempts)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := range attempts {
		data, _ := newTestPublicKey(t)
		wg.Go(func() {
			<-start
			_, errs[i] = e.create(e.ownerID, data, nil)
		})
	}

	close(start)
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++

			continue
		}

		require.ErrorIs(t, err, ErrSSHIdentityLimitReached)
	}

	require.Equal(t, 1, succeeded)
	require.Equal(t, maxSSHIdentitiesPerPrincipal, e.rows(t, e.ownerID))
}

func TestSSHIdentityCap(t *testing.T) {
	t.Parallel()

	t.Run("an expired identity does not count", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		oneDay := 1
		e.fill(t, e.ownerID, 1, &oneDay)
		e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal-1, nil)

		_, err := e.enroll(t, e.ownerID, nil)
		require.ErrorIs(t, err, ErrSSHIdentityLimitReached)

		e.advance(48 * time.Hour)

		_, err = e.enroll(t, e.ownerID, nil)
		require.NoError(t, err)
	})

	t.Run("a consumed single-use identity does not count", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)

		var last *models.SSHIdentity
		for range maxSSHIdentitiesPerPrincipal {
			identity, err := e.enrollForAPIKey(t)
			require.NoError(t, err)

			last = identity
		}

		_, err := e.enrollForAPIKey(t)
		require.ErrorIs(t, err, ErrSSHIdentityLimitReached)

		consumed, err := e.svc.ConsumeSSHIdentity(context.Background(), e.tenantID, last.Fingerprint)
		require.NoError(t, err)
		require.True(t, consumed)

		_, err = e.enrollForAPIKey(t)
		require.NoError(t, err)
	})

	t.Run("each principal has its own cap", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal, nil)

		_, err := e.enroll(t, e.memberID, nil)
		require.NoError(t, err)

		_, err = e.enrollForAPIKey(t)
		require.NoError(t, err)
	})

	t.Run("an API key's identities do not count against a user", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		for range maxSSHIdentitiesPerPrincipal {
			_, err := e.enrollForAPIKey(t)
			require.NoError(t, err)
		}

		_, err := e.enroll(t, e.ownerID, nil)
		require.NoError(t, err)
	})

	t.Run("an approval confirmed below the cap is refused at redeem once the cap is reached", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		data, fingerprint := newTestPublicKey(t)
		redeem, err := e.confirm(t, e.ownerID, fingerprint, []byte(data))
		require.NoError(t, err)

		e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal, nil)

		require.ErrorIs(t, redeem(), ErrSSHIdentityLimitReached)
		require.Equal(t, maxSSHIdentitiesPerPrincipal, e.rows(t, e.ownerID))
	})

	t.Run("an approval at the cap is refused at confirm", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal, nil)

		data, fingerprint := newTestPublicKey(t)
		_, err := e.confirm(t, e.ownerID, fingerprint, []byte(data))
		require.ErrorIs(t, err, ErrSSHIdentityLimitReached)
		require.Equal(t, maxSSHIdentitiesPerPrincipal, e.rows(t, e.ownerID))
	})

	t.Run("re-approving a key the principal owns succeeds at the cap", func(t *testing.T) {
		t.Parallel()

		e := setupSSHIdentityCapE2E(t)
		owned := e.fill(t, e.ownerID, maxSSHIdentitiesPerPrincipal, nil)

		require.NoError(t, e.approve(t, e.ownerID, owned[0].Fingerprint, owned[0].Data))
		require.Equal(t, maxSSHIdentitiesPerPrincipal, e.rows(t, e.ownerID))
	})
}
