package services

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEvaluateEnrollment(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	svc := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	const defaultIdentity = "AA:BB:CC:DD:EE:FF"

	cases := []struct {
		description string
		identity    string
		key         *models.ProvisioningKey
		paired      bool
		expected    enrollmentDecision
	}{
		{"a keyless enrollment (nil key) lands pending", "", nil, false, enrollPending},
		{"automatic accepts", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeAutomatic}, false, enrollAccept},
		{"manual stays pending", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeManual}, false, enrollPending},
		{"allowlist accepts a listed identity (case-insensitive)", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"aa:bb:cc:dd:ee:ff"}}, false, enrollAccept},
		{"allowlist accepts an identity that is not a MAC address", "SN-99f2", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"sn-99f2"}}, false, enrollAccept},
		{"allowlist rejects an unlisted identity", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"11:22:33:44:55:66"}}, false, enrollReject},
		{"an unknown mode stays pending", "", &models.ProvisioningKey{Mode: "bogus"}, false, enrollPending},
		{"paired accepts despite a manual key", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeManual}, true, enrollAccept},
		{"paired accepts despite an allowlist miss", "", &models.ProvisioningKey{Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"11:22:33:44:55:66"}}, true, enrollAccept},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			req := requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Identity: &requests.DeviceIdentity{MAC: cmp.Or(tc.identity, defaultIdentity)},
			}

			got := svc.evaluateEnrollment(context.Background(), tc.key, deviceAuth{DeviceAuth: req}, "uid", "host", tc.paired)
			require.Equal(t, tc.expected, got)
		})
	}
}

func TestEvaluateEnrollmentWebhook(t *testing.T) {
	clk := clock.NewFixed(now)

	storeMock := storemock.NewMockStore(t)
	svc := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(),
		WithEnrollmentWebhookCIDRs(ParseEnrollmentWebhookCIDRs("127.0.0.0/8,::1/128")), WithClock(clk))

	req := deviceAuth{
		TenantID: "00000000-0000-4000-0000-000000000000",
		Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
		Info:     &requests.DeviceInfo{ID: "debian"},
		clientIP: "203.0.113.7",
	}

	const secret = "s3cr3t"
	keyFor := func(url string) *models.ProvisioningKey {
		return &models.ProvisioningKey{Name: "ci", TenantID: req.TenantID, Mode: models.ProvisioningKeyModeWebhook, WebhookURL: url, WebhookSecret: secret}
	}

	t.Run("honors the integrator decision and signs the request", func(t *testing.T) {
		for _, decision := range []enrollmentDecision{enrollAccept, enrollReject, enrollPending} {
			var gotSignature string
			var gotBody []byte

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotSignature = r.Header.Get("X-ShellHub-Signature")
				gotBody, _ = io.ReadAll(r.Body)
				assert.NoError(t, json.NewEncoder(w).Encode(enrollmentWebhookResponse{Decision: string(decision)}))
			}))

			got := svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), req, "uid", "host", false)
			require.Equal(t, decision, got)
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(gotBody)
			require.Equal(t, hex.EncodeToString(mac.Sum(nil)), gotSignature)

			srv.Close()
		}
	})

	t.Run("sends the presented identity under the agreed key", func(t *testing.T) {
		var gotBody []byte

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotBody, _ = io.ReadAll(r.Body)
			assert.NoError(t, json.NewEncoder(w).Encode(enrollmentWebhookResponse{Decision: string(enrollAccept)}))
		}))
		defer srv.Close()

		serial := req
		serial.Identity = &requests.DeviceIdentity{MAC: "SN-99f2"}

		require.Equal(t, enrollAccept, svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), serial, "uid", "host", false))

		payload := map[string]any{}
		require.NoError(t, json.Unmarshal(gotBody, &payload))
		require.Equal(t, "SN-99f2", payload["identity"])
		require.NotContains(t, payload, "mac")
	})

	t.Run("fails closed to pending on a server error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		require.Equal(t, enrollPending, svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), req, "uid", "host", false))
	})

	t.Run("fails closed to pending when the integrator is unreachable", func(t *testing.T) {
		require.Equal(t, enrollPending, svc.evaluateEnrollment(context.Background(), keyFor("http://127.0.0.1:1"), req, "uid", "host", false))
	})

	t.Run("fails closed to pending on an unrecognized decision", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			assert.NoError(t, json.NewEncoder(w).Encode(enrollmentWebhookResponse{Decision: "maybe"}))
		}))
		defer srv.Close()

		require.Equal(t, enrollPending, svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), req, "uid", "host", false))
	})

	t.Run("fails closed to pending on a cancelled context", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			assert.NoError(t, json.NewEncoder(w).Encode(enrollmentWebhookResponse{Decision: string(enrollAccept)}))
		}))
		defer srv.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		require.Equal(t, enrollPending, svc.evaluateEnrollment(ctx, keyFor(srv.URL), req, "uid", "host", false))
	})

	t.Run("closes its connection once the integrator answers", func(t *testing.T) {
		var mu sync.Mutex
		states := map[net.Conn]http.ConnState{}

		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			assert.NoError(t, json.NewEncoder(w).Encode(enrollmentWebhookResponse{Decision: string(enrollAccept)}))
		}))
		srv.Config.ConnState = func(conn net.Conn, state http.ConnState) {
			mu.Lock()
			defer mu.Unlock()

			states[conn] = state
		}
		srv.Start()
		defer srv.Close()

		require.Equal(t, enrollAccept, svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), req, "uid", "host", false))

		require.Eventually(t, func() bool {
			mu.Lock()
			defer mu.Unlock()

			if len(states) == 0 {
				return false
			}

			for _, state := range states {
				if state != http.StateClosed {
					return false
				}
			}

			return true
		}, 5*time.Second, 10*time.Millisecond, "a webhook connection left open after the answer leaks a socket per device authorization")
	})

	t.Run("fails closed to pending on an answer over the size limit", func(t *testing.T) {
		answers := map[string]string{
			"padded inside the decision": `{"decision":"accept","padding":"` + strings.Repeat("x", enrollmentWebhookResponseMaxBytes) + `"}`,
			"padded after the decision":  `{"decision":"accept"}` + strings.Repeat(" ", enrollmentWebhookResponseMaxBytes),
		}

		for name, answer := range answers {
			t.Run(name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					_, _ = io.WriteString(w, answer)
				}))
				defer srv.Close()

				require.Equal(t, enrollPending, svc.evaluateEnrollment(context.Background(), keyFor(srv.URL), req, "uid", "host", false))
			})
		}
	})
}

func TestEnrollmentWebhookClientSSRF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Run("blocks a loopback webhook target by default", func(t *testing.T) {
		//nolint:noctx,bodyclose // the SSRF guard rejects the dial before any request is sent, so there is no response
		_, err := enrollmentWebhookClient(nil).Get(srv.URL)
		require.Error(t, err, "a webhook to loopback must be refused so it can't reach the host's own services")
	})

	t.Run("allows a target the operator explicitly permits", func(t *testing.T) {
		//nolint:noctx // exercising the dial path in a test
		resp, err := enrollmentWebhookClient(ParseEnrollmentWebhookCIDRs("127.0.0.0/8,::1/128")).Get(srv.URL)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	})
}

func TestParseEnrollmentWebhookCIDRs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		description string
		raw         string
		expected    []netip.Prefix
	}{
		{description: "empty is no prefix", raw: "", expected: nil},
		{
			description: "trims and splits on commas",
			raw:         " 10.0.0.0/8 , ::1/128 ",
			expected:    []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")},
		},
		{
			description: "skips empty and invalid entries",
			raw:         "10.0.0.0/8,,not-a-cidr,192.168.0.0/16",
			expected:    []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.0.0/16")},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.expected, ParseEnrollmentWebhookCIDRs(tc.raw))
		})
	}
}
