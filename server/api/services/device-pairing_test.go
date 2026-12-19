package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"regexp"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var pairingNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func cachedPairingExpiry(t *testing.T, cacheMock *cachemock.MockCache, code string, expiresAt time.Time) {
	t.Helper()

	cacheMock.
		On("Get", mock.Anything, "pairing_code_expiry/"+code, mock.Anything).
		Run(func(args mock.Arguments) {
			arg, ok := args.Get(2).(*time.Time)
			require.True(t, ok)
			*arg = expiresAt
		}).
		Return(nil).
		Once()
}

func TestCreateDevicePairing(t *testing.T) {
	deviceKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	devicePublicKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&deviceKey.PublicKey)}))

	unsigned := requests.DevicePairingCreate{
		Hostname:  "device1",
		Identity:  &requests.DeviceIdentity{MAC: "00:00:00:00:00:01"},
		Info:      &requests.DeviceInfo{ID: "ubuntu", PrettyName: "Ubuntu 24.04 LTS"},
		PublicKey: devicePublicKey,
	}

	issued, err := NewService(storemock.NewMockStore(t), privateKey, publicKey, cachemock.NewMockCache(t), WithClock(clock.NewFixed(pairingNow))).
		CreateDeviceAuthChallenge(context.TODO())
	require.NoError(t, err)

	sign := func(t *testing.T, key *rsa.PrivateKey, statement devicekey.Statement) *requests.DevicePairingCreate {
		t.Helper()

		signature, err := devicekey.Sign(key, statement)
		require.NoError(t, err)

		req := unsigned
		req.Challenge = statement.Challenge
		req.Signature = signature

		return &req
	}

	proven := sign(t, deviceKey, devicekey.Statement{Challenge: issued.Challenge, PublicKey: devicePublicKey, Pairing: true})

	holding := func(code string) *requests.DevicePairingCreate {
		req := *proven
		req.Code = code

		return &req
	}

	listsAcceptedByPublicKey := func(storeMock *storemock.MockStore, devices []models.Device, err error) {
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		queryOptionsMock.On("WithDeviceStatus", models.DeviceStatusAccepted).Return(nil).Maybe()
		queryOptionsMock.
			On("Match", &query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeOperator, Params: &query.FilterOperator{Name: "and"}},
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "public_key", Operator: "eq", Value: devicePublicKey}},
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "key_verified", Operator: "eq", Value: true}},
			}}).
			Return(nil).
			Once()
		queryOptionsMock.
			On("Paginate", &query.Paginator{Page: 1, PerPage: 1}).
			Return(nil).
			Once()
		storeMock.
			On("DeviceList", mock.Anything, mock.MatchedBy(func(sc scope.Scope) bool {
				return sc.IsValid() && !sc.IsBounded()
			}), store.DeviceAcceptableAsFalse, mock.MatchedBy(func(opts []store.QueryOption) bool { return len(opts) == 3 })).
			Return(devices, int64(len(devices)), err).
			Once()
	}

	notAlreadyAccepted := func(storeMock *storemock.MockStore) {
		listsAcceptedByPublicKey(storeMock, []models.Device{}, nil)
	}

	resolvesPairedDevice := func(storeMock *storemock.MockStore, device *models.Device, err error) {
		storeMock.
			On("DeviceResolve", mock.Anything, scope.MustBounded("tenant1"), store.DeviceUIDResolver, "uid1", mock.Anything).
			Return(device, err).
			Once()
	}

	cachedPairing := func(cacheMock *cachemock.MockCache, code string, pairing devicePairing) {
		cacheMock.
			On("Get", mock.Anything, "pairing_code/"+code, mock.Anything).
			Run(func(args mock.Arguments) {
				arg, ok := args.Get(2).(*devicePairing)
				require.True(t, ok)
				*arg = pairing
			}).
			Return(nil).
			Once()
	}

	acceptedPairing := devicePairing{
		PublicKey: devicePublicKey,
		Status:    models.DeviceStatusAccepted,
		Proven:    true,
		TenantID:  "tenant1",
		UID:       "uid1",
	}

	storesNewPairing := func(cacheMock *cachemock.MockCache, proven bool) {
		cacheMock.
			On("Set", mock.Anything, mock.MatchedBy(func(key string) bool {
				return regexp.MustCompile(`^pairing_code/[2-9A-HJKMNP-TV-Z]{8}$`).MatchString(key)
			}), mock.MatchedBy(func(pairing *devicePairing) bool {
				return pairing.Hostname == "device1" &&
					pairing.PublicKey == devicePublicKey &&
					pairing.Identity.MAC == "00:00:00:00:00:01" &&
					pairing.Info.PrettyName == "Ubuntu 24.04 LTS" &&
					pairing.Status == models.DeviceStatusPending &&
					pairing.Proven == proven &&
					pairing.TenantID == "" &&
					pairing.CreatedAt.Equal(pairingNow)
			}), devicePairingMaxLifetime).
			Return(nil).
			Once()
		cacheMock.
			On("Set", mock.Anything, mock.MatchedBy(func(key string) bool {
				return regexp.MustCompile(`^pairing_code_expiry/[2-9A-HJKMNP-TV-Z]{8}$`).MatchString(key)
			}), pairingNow.Add(devicePairingRenewal), devicePairingRenewal).
			Return(nil).
			Once()
	}

	type Expected struct {
		resume    bool
		tenantID  string
		reuseCode string
		expiresIn int
		staleCode string
		err       error
	}

	cases := []struct {
		description   string
		req           *requests.DevicePairingCreate
		requiredMocks func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore)
		expected      Expected
	}{
		{
			description: "mints a new code for a proven request that names none",
			req:         proven,
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, err: nil},
		},
		{
			description: "resumes when an accepted device already verified the public key",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(_ *cachemock.MockCache, storeMock *storemock.MockStore) {
				listsAcceptedByPublicKey(storeMock, []models.Device{
					{UID: "uid1", TenantID: "tenant1", Status: models.DeviceStatusAccepted, KeyVerifiedAt: &pairingNow},
				}, nil)
			},
			expected: Expected{resume: true, tenantID: "tenant1", err: nil},
		},
		{
			description: "returns the pending code the request names again, however it is written",
			req:         holding("wxyz-2k7q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", devicePairing{PublicKey: devicePublicKey, Status: models.DeviceStatusPending, Proven: true})
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(4*time.Minute))
			},
			expected: Expected{resume: false, reuseCode: "WXYZ2K7Q", expiresIn: 240, err: nil},
		},
		{
			description: "mints a new code when the code the request names was issued for another public key",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", devicePairing{PublicKey: "another public key", Status: models.DeviceStatusPending, Proven: true})
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(4*time.Minute))
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "mints a new code when the code the request names was minted for a request that did not prove the key",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", devicePairing{PublicKey: devicePublicKey, Status: models.DeviceStatusPending})
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(4*time.Minute))
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "mints a new code when the code the request names is unknown",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cacheMock.
					On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
					Return(nil).
					Once()
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "mints a new code, reading nothing from the cache, when the request names a code no pairing could have",
			req:         holding("WXYZ2K7Q/../../x"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, err: nil},
		},
		{
			description: "mints a new code when the code the request names expired",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", devicePairing{PublicKey: devicePublicKey, Status: models.DeviceStatusPending, Proven: true})
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", time.Time{})
				storesNewPairing(cacheMock, true)
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "mints a new code when the device the named code was accepted as is no longer accepted",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", acceptedPairing)
				resolvesPairedDevice(storeMock, nil, store.ErrNoDocuments)
				storesNewPairing(cacheMock, true)
				cacheMock.
					On("Delete", mock.Anything, "pairing_code/WXYZ2K7Q").
					Return(nil).
					Once()
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "resumes into the namespace the named code was accepted into before its device verified the key",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", acceptedPairing)
				resolvesPairedDevice(storeMock, &models.Device{UID: "uid1", TenantID: "tenant1", Status: models.DeviceStatusAccepted}, nil)
			},
			expected: Expected{resume: true, tenantID: "tenant1", err: nil},
		},
		{
			description: "fails without touching the cached code when the store cannot tell whether the key is accepted",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(_ *cachemock.MockCache, storeMock *storemock.MockStore) {
				listsAcceptedByPublicKey(storeMock, nil, errors.New("error", "", 0))
			},
			expected: Expected{resume: false, err: errors.New("error", "", 0)},
		},
		{
			description: "fails without dropping the code when the store cannot tell whether its device is still accepted",
			req:         holding("WXYZ2K7Q"),
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cachedPairing(cacheMock, "WXYZ2K7Q", acceptedPairing)
				resolvesPairedDevice(storeMock, nil, errors.New("error", "", 0))
			},
			expected: Expected{resume: false, err: errors.New("error", "", 0)},
		},
		{
			description: "fails when the cache cannot store the pairing",
			req:         proven,
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				notAlreadyAccepted(storeMock)
				cacheMock.
					On("Set", mock.Anything, mock.AnythingOfType("string"), mock.Anything, devicePairingMaxLifetime).
					Return(errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{resume: false, err: errors.New("error", "", 0)},
		},
		{
			description: "mints a code of its own for a request that names a code without proving the key",
			req: func() *requests.DevicePairingCreate {
				req := unsigned
				req.Code = "WXYZ2K7Q"

				return &req
			}(),
			requiredMocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				storesNewPairing(cacheMock, false)
			},
			expected: Expected{resume: false, staleCode: "WXYZ2K7Q", err: nil},
		},
		{
			description: "mints a code of its own, looking nothing up by the public key, for a request that does not prove the key",
			req:         &unsigned,
			requiredMocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				storesNewPairing(cacheMock, false)
			},
			expected: Expected{resume: false, err: nil},
		},
		{
			description: "refuses a challenge that comes without a signature",
			req: func() *requests.DevicePairingCreate {
				req := unsigned
				req.Challenge = issued.Challenge

				return &req
			}(),
			requiredMocks: func(*cachemock.MockCache, *storemock.MockStore) {},
			expected:      Expected{err: NewErrDeviceKeyVerificationRefused()},
		},
		{
			description:   "refuses a signature made by another key",
			req:           sign(t, otherKey, devicekey.Statement{Challenge: issued.Challenge, PublicKey: devicePublicKey, Pairing: true}),
			requiredMocks: func(*cachemock.MockCache, *storemock.MockStore) {},
			expected:      Expected{err: NewErrDeviceKeyVerificationRefused()},
		},
		{
			description:   "refuses a signature the device key made to authenticate",
			req:           sign(t, deviceKey, devicekey.Statement{Challenge: issued.Challenge, PublicKey: devicePublicKey}),
			requiredMocks: func(*cachemock.MockCache, *storemock.MockStore) {},
			expected:      Expected{err: NewErrDeviceKeyVerificationRefused()},
		},
		{
			description:   "refuses a signature over a challenge the server did not issue",
			req:           sign(t, deviceKey, devicekey.Statement{Challenge: "challenge", PublicKey: devicePublicKey, Pairing: true}),
			requiredMocks: func(*cachemock.MockCache, *storemock.MockStore) {},
			expected:      Expected{err: NewErrDeviceKeyVerificationRefused()},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			cacheMock := new(cachemock.MockCache)
			storeMock := new(storemock.MockStore)
			tc.requiredMocks(cacheMock, storeMock)

			service := NewService(storeMock, privateKey, publicKey, cacheMock, WithClock(clock.NewFixed(pairingNow)))

			pairing, err := service.CreateDevicePairing(context.TODO(), tc.req)
			require.Equal(tt, tc.expected.err, err)

			if tc.expected.err == nil {
				switch {
				case tc.expected.resume:
					require.Equal(tt, models.DeviceStatusAccepted, pairing.Status)
					require.Equal(tt, tc.expected.tenantID, pairing.TenantID)
					require.Empty(tt, pairing.Code)
				case tc.expected.reuseCode != "":
					require.Equal(tt, tc.expected.reuseCode, pairing.Code)
					require.Equal(tt, tc.expected.expiresIn, pairing.ExpiresIn)
					require.Equal(tt, models.DeviceStatusPending, pairing.Status)
				default:
					require.Regexp(tt, `^[2-9A-HJKMNP-TV-Z]{8}$`, pairing.Code)
					require.Equal(tt, int(devicePairingRenewal.Seconds()), pairing.ExpiresIn)
					require.Equal(tt, models.DeviceStatusPending, pairing.Status)
					require.NotEqual(tt, tc.expected.staleCode, pairing.Code)
					require.Empty(tt, pairing.TenantID)
				}
			}

			cacheMock.AssertExpectations(tt)
			storeMock.AssertExpectations(tt)
		})
	}
}

func TestGetDevicePairingStatus(t *testing.T) {
	storeMock := new(storemock.MockStore)

	cachedPendingPairing := func(cacheMock *cachemock.MockCache, createdAt time.Time) {
		cacheMock.
			On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
			Run(func(args mock.Arguments) {
				arg, ok := args.Get(2).(*devicePairing)
				require.True(t, ok)
				*arg = devicePairing{
					PublicKey: "public-key",
					Status:    models.DeviceStatusPending,
					CreatedAt: createdAt,
				}
			}).
			Return(nil).
			Once()
	}

	renewsUntil := func(cacheMock *cachemock.MockCache, ttl time.Duration) {
		cacheMock.
			On("Set", mock.Anything, "pairing_code_expiry/WXYZ2K7Q", pairingNow.Add(ttl), ttl).
			Return(nil).
			Once()
	}

	type Expected struct {
		status *models.DevicePairingStatus
		err    error
	}

	cases := []struct {
		description   string
		code          string
		requiredMocks func(cacheMock *cachemock.MockCache)
		expected      Expected
	}{
		{
			description: "fails when the code is unknown or expired",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cacheMock.
					On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
					Return(nil).
					Once()
			},
			expected: Expected{
				status: nil,
				err:    NewErrDevicePairingCodeNotFound("WXYZ2K7Q", nil),
			},
		},
		{
			description: "fails when the pending code stopped being renewed",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cachedPendingPairing(cacheMock, pairingNow.Add(-15*time.Minute))
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", time.Time{})
			},
			expected: Expected{
				status: nil,
				err:    NewErrDevicePairingCodeNotFound("WXYZ2K7Q", nil),
			},
		},
		{
			description: "renews the pending code for another full TTL",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cachedPendingPairing(cacheMock, pairingNow.Add(-20*time.Minute))
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(2*time.Minute))
				renewsUntil(cacheMock, devicePairingRenewal)
			},
			expected: Expected{
				status: &models.DevicePairingStatus{Status: models.DeviceStatusPending, ExpiresIn: 600},
				err:    nil,
			},
		},
		{
			description: "renews the pending code no further than an hour after its creation",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cachedPendingPairing(cacheMock, pairingNow.Add(-55*time.Minute))
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(3*time.Minute))
				renewsUntil(cacheMock, 5*time.Minute)
			},
			expected: Expected{
				status: &models.DevicePairingStatus{Status: models.DeviceStatusPending, ExpiresIn: 300},
				err:    nil,
			},
		},
		{
			description: "stops renewing once the code reached its hour",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cachedPendingPairing(cacheMock, pairingNow.Add(-58*time.Minute))
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(2*time.Minute))
			},
			expected: Expected{
				status: &models.DevicePairingStatus{Status: models.DeviceStatusPending, ExpiresIn: 120},
				err:    nil,
			},
		},
		{
			description: "succeeds once the pairing is accepted",
			code:        "WXYZ2K7Q",
			requiredMocks: func(cacheMock *cachemock.MockCache) {
				cacheMock.
					On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
					Run(func(args mock.Arguments) {
						arg, ok := args.Get(2).(*devicePairing)
						require.True(t, ok)
						*arg = devicePairing{
							PublicKey: "public-key",
							Status:    models.DeviceStatusAccepted,
							TenantID:  "tenant1",
						}
					}).
					Return(nil).
					Once()
			},
			expected: Expected{
				status: &models.DevicePairingStatus{Status: models.DeviceStatusAccepted, TenantID: "tenant1"},
				err:    nil,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			cacheMock := new(cachemock.MockCache)
			tc.requiredMocks(cacheMock)

			service := NewService(storeMock, privateKey, publicKey, cacheMock, WithClock(clock.NewFixed(pairingNow)))

			status, err := service.GetDevicePairingStatus(context.TODO(), tc.code)
			require.Equal(tt, tc.expected, Expected{status, err})

			cacheMock.AssertExpectations(tt)
		})
	}
}

func TestAcceptDevicePairing(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "tenant1",
		Members: []models.Member{
			{ID: "owner1", Role: authorizer.RoleOwner},
			{ID: "observer1", Role: authorizer.RoleObserver},
		},
	}

	populatePairingWithStatus := func(cacheMock *cachemock.MockCache, status models.DeviceStatus) {
		cacheMock.
			On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
			Run(func(args mock.Arguments) {
				arg, ok := args.Get(2).(*devicePairing)
				require.True(t, ok)
				*arg = devicePairing{
					Hostname:  "device1",
					Identity:  &models.DeviceIdentity{MAC: "00:00:00:00:00:01"},
					PublicKey: "public-key",
					Status:    status,
				}
			}).
			Return(nil).
			Once()
	}

	populatePairing := func(cacheMock *cachemock.MockCache) {
		populatePairingWithStatus(cacheMock, models.DeviceStatusPending)
		cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", pairingNow.Add(5*time.Minute))
	}

	cases := []struct {
		description   string
		userID        string
		req           *requests.DevicePairingAccept
		requiredMocks func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore)
		expectedErr   error
	}{
		{
			description:   "fails when the code is not a well-formed pairing code",
			userID:        "owner1",
			req:           &requests.DevicePairingAccept{Code: "00000000", TenantID: "tenant1"},
			requiredMocks: func(_ *cachemock.MockCache, _ *storemock.MockStore) {},
			expectedErr:   NewErrDevicePairingCodeNotFound("00000000", nil),
		},
		{
			description: "fails when the code is unknown or expired",
			userID:      "owner1",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				cacheMock.
					On("Get", mock.Anything, "pairing_code/WXYZ2K7Q", mock.Anything).
					Return(nil).
					Once()
			},
			expectedErr: NewErrDevicePairingCodeNotFound("WXYZ2K7Q", nil),
		},
		{
			description: "fails when the code was already accepted",
			userID:      "owner1",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				populatePairingWithStatus(cacheMock, models.DeviceStatusAccepted)
			},
			expectedErr: NewErrDevicePairingCodeNotFound("WXYZ2K7Q", nil),
		},
		{
			description: "fails when the pending code stopped being renewed",
			userID:      "owner1",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				populatePairingWithStatus(cacheMock, models.DeviceStatusPending)
				cachedPairingExpiry(t, cacheMock, "WXYZ2K7Q", time.Time{})
			},
			expectedErr: NewErrDevicePairingCodeNotFound("WXYZ2K7Q", nil),
		},
		{
			description: "fails when the chosen namespace does not exist",
			userID:      "owner1",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				populatePairing(cacheMock)
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expectedErr: NewErrNamespaceNotFound("tenant1", store.ErrNoDocuments),
		},
		{
			description: "fails when the user is not a member of the chosen namespace",
			userID:      "intruder",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				populatePairing(cacheMock)
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expectedErr: NewErrNamespaceMemberNotFound("intruder", nil),
		},
		{
			description: "fails when the member cannot accept devices",
			userID:      "observer1",
			req:         &requests.DevicePairingAccept{Code: "WXYZ2K7Q", TenantID: "tenant1"},
			requiredMocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				populatePairing(cacheMock)
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expectedErr: NewErrRoleForbidden(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			cacheMock := new(cachemock.MockCache)
			storeMock := new(storemock.MockStore)

			tc.requiredMocks(cacheMock, storeMock)

			service := NewService(storeMock, privateKey, publicKey, cacheMock, WithClock(clock.NewFixed(pairingNow)))

			accepted, err := service.AcceptDevicePairing(context.TODO(), tc.userID, tc.req)
			require.Equal(tt, tc.expectedErr, err)
			require.Nil(tt, accepted)

			cacheMock.AssertExpectations(tt)
			storeMock.AssertExpectations(tt)
		})
	}
}
