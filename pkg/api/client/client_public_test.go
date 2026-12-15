package client

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	mock "github.com/jarcoal/httpmock"
	reversermock "github.com/shellhub-io/shellhub/pkg/api/client/reverser/mocks"
	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/revdial"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetInfo(t *testing.T) {
	type Expected struct {
		info *models.Info
		err  error
	}

	tests := []struct {
		description   string
		version       string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "success to get info",
			version:     "v0.13.0",
			requiredMocks: func() {
				responder, _ := mock.NewJsonResponder(200, models.Info{
					Version: "v0.13.0",
					Endpoints: models.Endpoints{
						API: "cloud.shellhub.io:443",
						SSH: "cloud.shellhub.io:2222",
					},
				})

				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", responder)
			},
			expected: Expected{
				info: &models.Info{
					Version: "v0.13.0",
					Endpoints: models.Endpoints{
						API: "cloud.shellhub.io:443",
						SSH: "cloud.shellhub.io:2222",
					},
				},
				err: nil,
			},
		},
		{
			description: "success to get info after retry",
			version:     "v0.13.0",
			requiredMocks: func() {
				fail := mock.NewErrorResponder(errors.New("error on request"))
				success, _ := mock.NewJsonResponder(200, models.Info{
					Version: "v0.13.0",
					Endpoints: models.Endpoints{
						API: "cloud.shellhub.io:443",
						SSH: "cloud.shellhub.io:2222",
					},
				})

				responder := fail.
					Then(fail).
					Then(fail).
					Then(success)

				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", responder)
			},
			expected: Expected{
				info: &models.Info{
					Version: "v0.13.0",
					Endpoints: models.Endpoints{
						API: "cloud.shellhub.io:443",
						SSH: "cloud.shellhub.io:2222",
					},
				},
				err: nil,
			},
		},
		{
			description: "failed when resource is not found",
			version:     "v0.13.0",
			requiredMocks: func() {
				responder, _ := mock.NewJsonResponder(404, nil)

				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", responder)
			},
			expected: Expected{
				info: nil,
				err:  ErrNotFound,
			},
		},
		{
			description: "failed when request is missformated",
			version:     "v0.13.0",
			requiredMocks: func() {
				responder, _ := mock.NewJsonResponder(400, nil)

				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", responder)
			},
			expected: Expected{
				info: nil,
				err:  ErrBadRequest,
			},
		},
		{
			description: "failed when device request return an unmaped error code",
			version:     "v0.13.0",
			requiredMocks: func() {
				responder, _ := mock.NewJsonResponder(418, nil)

				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", responder)
			},
			expected: Expected{
				info: nil,
				err:  errors.Join(ErrUnknown, errors.New("418")),
			},
		},
		{
			description: "failed when the response succeeds with an empty body",
			version:     "v0.13.0",
			requiredMocks: func() {
				mock.RegisterResponder("GET", "/info?agent_version=v0.13.0", mock.NewStringResponder(200, ""))
			},
			expected: Expected{
				info: nil,
				err:  ErrEmptyResponse,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
			require.NoError(t, err)

			client, ok := cli.(*client)
			assert.True(t, ok)

			mock.ActivateNonDefault(client.http.GetClient())
			defer mock.DeactivateAndReset()

			test.requiredMocks()

			info, err := cli.GetInfo(test.version)
			assert.Equal(t, test.expected, Expected{info, err})
		})
	}
}

func TestAuthDevice(t *testing.T) {
	type Expected struct {
		response *models.DeviceAuthResponse
		err      error
	}

	tests := []struct {
		description   string
		request       *models.DeviceAuthRequest
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "success to auth device",
			request: &models.DeviceAuthRequest{
				Info: &models.DeviceInfo{
					ID:         "manjaro",
					PrettyName: "Manjaro",
					Version:    "latest",
					Arch:       "amd64",
					Platform:   "docker",
				},
				DeviceAuth: &models.DeviceAuth{
					Hostname: "83-18-77-25-78-0d",
					Identity: &models.DeviceIdentity{
						MAC: "83:18:77:25:78:0d",
					},
					TenantID:  "00000000-0000-4000-0000-000000000000",
					PublicKey: "",
				},
			},
			requiredMocks: func() {
				responder, _ := mock.NewJsonResponder(200, models.DeviceAuthResponse{ //nolint:gosec // G101: test fixture
					UID:       "3a471bd84c88b28c4e4f8e27caee40e7b14798325e6dd85aa62d54e27fd11117",
					Token:     "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
					Name:      "83-18-77-25-78-0d",
					Namespace: "00000000-0000-4000-0000-000000000000",
				})

				mock.RegisterResponder("POST", "/api/devices/auth", responder)
			},
			expected: Expected{
				response: &models.DeviceAuthResponse{ //nolint:gosec // G101: test fixture
					UID:       "3a471bd84c88b28c4e4f8e27caee40e7b14798325e6dd85aa62d54e27fd11117",
					Token:     "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
					Name:      "83-18-77-25-78-0d",
					Namespace: "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "success to auth after any error",
			request: &models.DeviceAuthRequest{
				Info: &models.DeviceInfo{
					ID:         "manjaro",
					PrettyName: "Manjaro",
					Version:    "latest",
					Arch:       "amd64",
					Platform:   "docker",
				},
				DeviceAuth: &models.DeviceAuth{
					Hostname: "83-18-77-25-78-0d",
					Identity: &models.DeviceIdentity{
						MAC: "83:18:77:25:78:0d",
					},
					TenantID:  "00000000-0000-4000-0000-000000000000",
					PublicKey: "",
				},
			},
			requiredMocks: func() {
				fail, _ := mock.NewJsonResponder(404, nil)
				success, _ := mock.NewJsonResponder(200, models.DeviceAuthResponse{ //nolint:gosec // G101: test fixture
					UID:       "3a471bd84c88b28c4e4f8e27caee40e7b14798325e6dd85aa62d54e27fd11117",
					Token:     "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
					Name:      "83-18-77-25-78-0d",
					Namespace: "00000000-0000-4000-0000-000000000000",
				})

				responder := fail.
					Then(fail).
					Then(fail).Then(success)

				mock.RegisterResponder("POST", "/api/devices/auth", responder)
			},
			expected: Expected{
				response: &models.DeviceAuthResponse{ //nolint:gosec // G101: test fixture
					UID:       "3a471bd84c88b28c4e4f8e27caee40e7b14798325e6dd85aa62d54e27fd11117",
					Token:     "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
					Name:      "83-18-77-25-78-0d",
					Namespace: "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "failed when the response succeeds with an empty body",
			request: &models.DeviceAuthRequest{
				Info: &models.DeviceInfo{
					ID:         "manjaro",
					PrettyName: "Manjaro",
					Version:    "latest",
					Arch:       "amd64",
					Platform:   "docker",
				},
				DeviceAuth: &models.DeviceAuth{
					Hostname: "83-18-77-25-78-0d",
					Identity: &models.DeviceIdentity{
						MAC: "83:18:77:25:78:0d",
					},
					TenantID:  "00000000-0000-4000-0000-000000000000",
					PublicKey: "",
				},
			},
			requiredMocks: func() {
				mock.RegisterResponder("POST", "/api/devices/auth", mock.NewStringResponder(200, ""))
			},
			expected: Expected{
				response: nil,
				err:      ErrEmptyResponse,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
			require.NoError(t, err)

			client, ok := cli.(*client)
			assert.True(t, ok)

			mock.ActivateNonDefault(client.http.GetClient())
			defer mock.DeactivateAndReset()

			test.requiredMocks()

			response, err := cli.AuthDevice(context.Background(), test.request, nil)
			assert.Equal(t, test.expected, Expected{response, err})
		})
	}
}

func TestAuthDeviceRetriesOnlyWhatAnOperatorCanResolve(t *testing.T) {
	tests := []struct {
		description string
		status      int
		recovers    bool
		attempts    int
		refusal     error
	}{
		{
			description: "gives up on a request the server calls malformed",
			status:      http.StatusBadRequest,
			attempts:    1,
			refusal:     ErrBadRequest,
		},
		{
			description: "gives up on a request the server cannot process",
			status:      http.StatusUnprocessableEntity,
			attempts:    1,
			refusal:     ErrUnknown,
		},
		{
			description: "gives up when the device is not authorized",
			status:      http.StatusUnauthorized,
			attempts:    1,
			refusal:     ErrUnauthorized,
		},
		{
			description: "gives up when the device conflicts with one already registered",
			status:      http.StatusConflict,
			attempts:    1,
			refusal:     ErrConflict,
		},
		{
			description: "waits for a namespace that does not exist yet",
			status:      http.StatusNotFound,
			recovers:    true,
			attempts:    2,
		},
		{
			description: "waits for a namespace that is at its device limit",
			status:      http.StatusPaymentRequired,
			recovers:    true,
			attempts:    2,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
			require.NoError(t, err)

			client, ok := cli.(*client)
			require.True(t, ok)

			mock.ActivateNonDefault(client.http.GetClient())
			defer mock.DeactivateAndReset()

			refusal := mock.NewStringResponder(test.status, `{"message":"the server refused the device"}`)
			if test.recovers {
				accepted, _ := mock.NewJsonResponder(200, models.DeviceAuthResponse{Name: "83-18-77-25-78-0d"})
				refusal = refusal.Then(accepted)
			}

			mock.RegisterResponder("POST", "/api/devices/auth", refusal)

			response, err := cli.AuthDevice(context.Background(), &models.DeviceAuthRequest{
				Info: &models.DeviceInfo{ID: "manjaro", PrettyName: "Manjaro", Version: "latest", Arch: "amd64"},
				DeviceAuth: &models.DeviceAuth{
					Hostname:  "83-18-77-25-78-0d",
					Identity:  &models.DeviceIdentity{MAC: "83:18:77:25:78:0d"},
					TenantID:  "00000000-0000-4000-0000-000000000000",
					PublicKey: "",
				},
			}, nil)

			if test.recovers {
				require.NoError(t, err)
				assert.NotNil(t, response)
			} else {
				assert.Nil(t, response)
				require.ErrorIs(t, err, test.refusal)
				require.ErrorContains(t, err, "the server refused the device", "the server's reason was lost")
			}

			calls := 0
			for _, count := range mock.GetCallCountInfo() {
				calls += count
			}

			assert.Equal(t, test.attempts, calls)
		})
	}
}

func TestAuthPublicKey(t *testing.T) {
	type Signature struct {
		Username  string `json:"Username"`
		Namespace string `json:"Namespace"`
	}

	sig := &Signature{
		Username:  "test",
		Namespace: "namespace",
	}

	sigBytes, err := json.Marshal(sig)
	require.NoError(t, err)

	sigString := string(sigBytes)
	t.Log(sigString)

	type Expected struct {
		response *models.PublicKeyAuthResponse
		err      error
	}

	tests := []struct {
		description   string
		request       *models.PublicKeyAuthRequest
		token         string
		requiredMocks func(client *http.Client)
		expected      Expected
	}{
		{
			description: "fail to auth public key when token is empty",
			token:       "",
			request: &models.PublicKeyAuthRequest{
				Fingerprint: "cd:8a:1b:73:03:47:15:3c:7c:2b:df:5d:b9:64:63:77",
				Data:        `{"Username":"test","Namespace":"namespace"}`,
			},
			requiredMocks: func(_ *http.Client) {
				responder, _ := mock.NewJsonResponder(401, nil)

				mock.RegisterResponder("POST", "/api/auth/ssh", responder)
			},
			expected: Expected{
				response: nil,
				err:      ErrUnauthorized,
			},
		},
		{ //nolint:gosec // G101: test fixture
			description: "fail to auth public key when a request field is not set",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			request: &models.PublicKeyAuthRequest{
				Fingerprint: "cd:8a:1b:73:03:47:15:3c:7c:2b:df:5d:b9:64:63:77",
			},
			requiredMocks: func(_ *http.Client) {
				responder, _ := mock.NewJsonResponder(400, nil)

				mock.RegisterResponder("POST", "/api/auth/ssh", responder)
			},
			expected: Expected{
				response: nil,
				err:      ErrBadRequest,
			},
		},
		{ //nolint:gosec // G101: test fixture
			description: "fail to auth public key when the key is not found",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			request: &models.PublicKeyAuthRequest{
				Fingerprint: "cd:8a:1b:73:03:47:15:3c:7c:2b:df:5d:b9:64:63:77",
				Data:        `{"Username":"test","Namespace":"namespace"}`,
			},
			requiredMocks: func(_ *http.Client) {
				responder, _ := mock.NewJsonResponder(404, nil)

				mock.RegisterResponder("POST", "/api/auth/ssh", responder)
			},
			expected: Expected{
				response: nil,
				err:      ErrNotFound,
			},
		},
		{ //nolint:gosec // G101: test fixture
			description: "success to auth public key",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			request: &models.PublicKeyAuthRequest{
				Fingerprint: "cd:8a:1b:73:03:47:15:3c:7c:2b:df:5d:b9:64:63:77",
				Data:        `{"Username":"test","Namespace":"namespace"}`,
			},
			requiredMocks: func(_ *http.Client) {
				responder, _ := mock.NewJsonResponder(200, models.PublicKeyAuthResponse{
					Signature: "hgihFKUWAr1QB87Eb7FiBu9pMjTLLBgLXEqNIYd4S+UoOZ7xqozEMds9EvwB1TwCjMa+uAmZsB7qtARVvoVPrUNp/OBQ7iKzV2+GpIpRFfEqa0ugQBf+XQBfo/irDnH/wAixgoqC3KUyIk+nQxwz7wvgVDB0WTxD2eK9TzyD3WIOSVGlPWNytx7HTP0TTN5EJ0tjj/H4v1F9t+8Nd3ZGUz0z73rZ3qKbzXBJBkRyyDDtWo9lGIOcz5e4LcgojNVxznsHDXJ/2gBnRL6JHZQm6v3gCpzZRRXA+cagSSuJzWQwwDmwydfiAJsbSPeen4+X+IEkfrXBW1KHMRsZh1AtTw==",
				})

				mock.RegisterResponder("POST", "/api/auth/ssh", responder)
			},
			expected: Expected{
				response: &models.PublicKeyAuthResponse{
					Signature: "hgihFKUWAr1QB87Eb7FiBu9pMjTLLBgLXEqNIYd4S+UoOZ7xqozEMds9EvwB1TwCjMa+uAmZsB7qtARVvoVPrUNp/OBQ7iKzV2+GpIpRFfEqa0ugQBf+XQBfo/irDnH/wAixgoqC3KUyIk+nQxwz7wvgVDB0WTxD2eK9TzyD3WIOSVGlPWNytx7HTP0TTN5EJ0tjj/H4v1F9t+8Nd3ZGUz0z73rZ3qKbzXBJBkRyyDDtWo9lGIOcz5e4LcgojNVxznsHDXJ/2gBnRL6JHZQm6v3gCpzZRRXA+cagSSuJzWQwwDmwydfiAJsbSPeen4+X+IEkfrXBW1KHMRsZh1AtTw==",
				},
				err: nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
			require.NoError(t, err)

			client, ok := cli.(*client)
			assert.True(t, ok)

			mock.ActivateNonDefault(client.http.GetClient())
			defer mock.DeactivateAndReset()

			test.requiredMocks(client.http.GetClient())

			response, err := cli.AuthPublicKey(context.Background(), test.request, test.token)
			assert.Equal(t, test.expected, Expected{response, err})
		})
	}
}

func TestReverseListener(t *testing.T) {
	mock := reversermock.NewMockReverser(t)

	tests := []struct {
		description   string
		token         string
		requiredMocks func()
		expected      error
	}{
		{
			description:   "fail when token is empty",
			token:         "",
			requiredMocks: func() {},
			expected:      errors.New("token is empty"),
		},
		{ //nolint:gosec // G101: well-known jwt.io example token, not a real credential
			description: "fail when cannot auth the agent on the SSH server",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			requiredMocks: func() {
				mock.On("Auth", context.Background(), "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c", "").Return(errors.New("")).Once()
			},
			expected: errors.New(""),
		},
		{ //nolint:gosec // G101: well-known jwt.io example token, not a real credential
			description: "fail when cannot create a new reverse listener",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			requiredMocks: func() {
				mock.On("Auth", context.Background(), "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c", "").Return(nil).Once()

				mock.On("NewListener").Return(nil, errors.New("")).Once()
			},
			expected: errors.New(""),
		},
		{ //nolint:gosec // G101: well-known jwt.io example token, not a real credential
			description: "success to create a new reverse listener",
			token:       "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			requiredMocks: func() {
				mock.On("Auth", context.Background(), "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c", "").Return(nil).Once()

				mock.On("NewListener").Return(new(revdial.Listener), nil).Once()
			},
			expected: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			ctx := context.Background()

			cli, err := NewClient("https://www.cloud.shellhub.io/", WithReverser(mock))
			require.NoError(t, err)

			test.requiredMocks()

			_, err = cli.NewReverseListenerV1(ctx, test.token, "")
			assert.Equal(t, test.expected, err)
		})
	}
}

func TestAuthDeviceProvesTheKeyOnEveryAttempt(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const tenant = "00000000-0000-4000-0000-000000000000"

	request := func() *models.DeviceAuthRequest {
		return &models.DeviceAuthRequest{
			Info: &models.DeviceInfo{ID: "debian"},
			DeviceAuth: &models.DeviceAuth{
				Hostname:  "device",
				TenantID:  tenant,
				PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)})),
			},
		}
	}

	setup := func(t *testing.T) Client {
		t.Helper()

		cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
		require.NoError(t, err)

		client, ok := cli.(*client)
		require.True(t, ok)

		mock.ActivateNonDefault(client.http.GetClient())
		t.Cleanup(mock.DeactivateAndReset)

		return cli
	}

	sent := func(t *testing.T, bodies *[]models.DeviceAuthRequest, responder mock.Responder) mock.Responder {
		t.Helper()

		return func(r *http.Request) (*http.Response, error) {
			var body models.DeviceAuthRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			*bodies = append(*bodies, body)

			return responder(r)
		}
	}

	accepted, err := mock.NewJsonResponder(http.StatusOK, models.DeviceAuthResponse{UID: "uid", Token: "token"})
	require.NoError(t, err)

	for _, refused := range []int{http.StatusNotFound, http.StatusForbidden} {
		t.Run(fmt.Sprintf("signs a fresh challenge on the retry after a %d", refused), func(t *testing.T) {
			cli := setup(t)

			first, err := mock.NewJsonResponder(http.StatusOK, models.DeviceAuthChallenge{Challenge: "first", ExpiresIn: 60})
			require.NoError(t, err)

			second, err := mock.NewJsonResponder(http.StatusOK, models.DeviceAuthChallenge{Challenge: "second", ExpiresIn: 60})
			require.NoError(t, err)

			mock.RegisterResponder("POST", "/api/devices/auth/challenge", first.Then(second))

			var bodies []models.DeviceAuthRequest
			mock.RegisterResponder("POST", "/api/devices/auth", sent(t, &bodies, mock.NewStringResponder(refused, `{"message":"refused"}`).Then(accepted)))

			req := request()
			_, err = cli.AuthDevice(context.Background(), req, key)
			require.NoError(t, err)
			assert.Empty(t, req.Challenge, "the caller's request is left as it was")
			assert.Empty(t, req.Signature, "the caller's request is left as it was")

			require.Len(t, bodies, 2)
			for i, challenge := range []string{"first", "second"} {
				assert.Equal(t, challenge, bodies[i].Challenge)
				assert.NoError(t, devicekey.Verify(devicekey.Statement{Challenge: challenge, TenantID: tenant, PublicKey: bodies[i].PublicKey}, bodies[i].Signature))
			}
		})
	}

	for _, status := range []int{http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnauthorized} {
		t.Run(fmt.Sprintf("authenticates without a signature when the server answers %d for a challenge", status), func(t *testing.T) {
			cli := setup(t)

			mock.RegisterResponder("POST", "/api/devices/auth/challenge", mock.NewStringResponder(status, ""))

			var bodies []models.DeviceAuthRequest
			mock.RegisterResponder("POST", "/api/devices/auth", sent(t, &bodies, accepted))

			_, err := cli.AuthDevice(context.Background(), request(), key)
			require.NoError(t, err)

			require.Len(t, bodies, 1)
			assert.Empty(t, bodies[0].Challenge)
			assert.Empty(t, bodies[0].Signature)
		})
	}

	t.Run("stops when the challenge cannot be fetched", func(t *testing.T) {
		cli := setup(t)

		mock.RegisterResponder("POST", "/api/devices/auth/challenge", mock.NewStringResponder(http.StatusBadRequest, ""))

		_, err := cli.AuthDevice(context.Background(), request(), key)
		require.ErrorIs(t, err, ErrBadRequest)
		assert.Zero(t, mock.GetCallCountInfo()["POST https://www.cloud.shellhub.io/api/devices/auth"])
	})
}

func TestCreateDevicePairingProvesTheKeyOnEveryAttempt(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	request := func() *models.DevicePairingRequest {
		return &models.DevicePairingRequest{
			Hostname:  "device",
			Info:      &models.DeviceInfo{ID: "debian"},
			PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)})),
		}
	}

	setup := func(t *testing.T) Client {
		t.Helper()

		cli, err := NewClient("https://www.cloud.shellhub.io/", withImmediateRetries())
		require.NoError(t, err)

		client, ok := cli.(*client)
		require.True(t, ok)

		mock.ActivateNonDefault(client.http.GetClient())
		t.Cleanup(mock.DeactivateAndReset)

		return cli
	}

	sent := func(t *testing.T, bodies *[]models.DevicePairingRequest, responder mock.Responder) mock.Responder {
		t.Helper()

		return func(r *http.Request) (*http.Response, error) {
			var body models.DevicePairingRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			*bodies = append(*bodies, body)

			return responder(r)
		}
	}

	pending, err := mock.NewJsonResponder(http.StatusOK, models.DevicePairing{Code: "ABCD1234", Status: models.DeviceStatusPending})
	require.NoError(t, err)

	t.Run("signs a fresh challenge, as a pairing, on the retry after the server failed", func(t *testing.T) {
		cli := setup(t)

		first, err := mock.NewJsonResponder(http.StatusOK, models.DeviceAuthChallenge{Challenge: "first", ExpiresIn: 60})
		require.NoError(t, err)

		second, err := mock.NewJsonResponder(http.StatusOK, models.DeviceAuthChallenge{Challenge: "second", ExpiresIn: 60})
		require.NoError(t, err)

		mock.RegisterResponder("POST", "/api/devices/auth/challenge", first.Then(second))

		var bodies []models.DevicePairingRequest
		mock.RegisterResponder("POST", "/api/devices/pairing", sent(t, &bodies, mock.NewStringResponder(http.StatusServiceUnavailable, "").Then(pending)))

		req := request()
		pairing, err := cli.CreateDevicePairing(context.Background(), req, key)
		require.NoError(t, err)
		assert.Equal(t, "ABCD1234", pairing.Code)
		assert.Empty(t, req.Challenge, "the caller's request is left as it was")
		assert.Empty(t, req.Signature, "the caller's request is left as it was")

		require.Len(t, bodies, 2)
		for i, challenge := range []string{"first", "second"} {
			assert.Equal(t, challenge, bodies[i].Challenge)
			require.NoError(t, devicekey.Verify(devicekey.Statement{Challenge: challenge, PublicKey: bodies[i].PublicKey, Pairing: true}, bodies[i].Signature))
			assert.ErrorIs(t, devicekey.Verify(devicekey.Statement{Challenge: challenge, PublicKey: bodies[i].PublicKey}, bodies[i].Signature), devicekey.ErrInvalidSignature,
				"a pairing's signature authenticated a device")
		}
	})

	for _, status := range []int{http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnauthorized} {
		t.Run(fmt.Sprintf("pairs without a signature when the server answers %d for a challenge", status), func(t *testing.T) {
			cli := setup(t)

			mock.RegisterResponder("POST", "/api/devices/auth/challenge", mock.NewStringResponder(status, ""))

			var bodies []models.DevicePairingRequest
			mock.RegisterResponder("POST", "/api/devices/pairing", sent(t, &bodies, pending))

			_, err := cli.CreateDevicePairing(context.Background(), request(), key)
			require.NoError(t, err)

			require.Len(t, bodies, 1)
			assert.Empty(t, bodies[0].Challenge)
			assert.Empty(t, bodies[0].Signature)
		})
	}

	t.Run("pairs without a signature, asking for no challenge, when there is no key", func(t *testing.T) {
		cli := setup(t)

		var bodies []models.DevicePairingRequest
		mock.RegisterResponder("POST", "/api/devices/pairing", sent(t, &bodies, pending))

		_, err := cli.CreateDevicePairing(context.Background(), request(), nil)
		require.NoError(t, err)

		require.Len(t, bodies, 1)
		assert.Empty(t, bodies[0].Challenge)
		assert.Empty(t, bodies[0].Signature)
		assert.Zero(t, mock.GetCallCountInfo()["POST https://www.cloud.shellhub.io/api/devices/auth/challenge"])
	})

	t.Run("stops when the challenge cannot be fetched", func(t *testing.T) {
		cli := setup(t)

		mock.RegisterResponder("POST", "/api/devices/auth/challenge", mock.NewStringResponder(http.StatusBadRequest, ""))

		_, err := cli.CreateDevicePairing(context.Background(), request(), key)
		require.ErrorIs(t, err, ErrBadRequest)
		assert.Zero(t, mock.GetCallCountInfo()["POST https://www.cloud.shellhub.io/api/devices/pairing"])
	})
}

func TestCallsEndWhenTheirContextEnds(t *testing.T) {
	tests := []struct {
		description string
		method      string
		path        string
		call        func(ctx context.Context, cli Client) error
	}{
		{
			description: "creating a pairing code",
			method:      "POST",
			path:        "/api/devices/pairing",
			call: func(ctx context.Context, cli Client) error {
				_, err := cli.CreateDevicePairing(ctx, &models.DevicePairingRequest{Hostname: "device"}, nil)

				return err
			},
		},
		{
			description: "polling a pairing code's status",
			method:      "GET",
			path:        "/api/devices/pairing/ABCD1234/status",
			call: func(ctx context.Context, cli Client) error {
				_, err := cli.GetDevicePairingStatus(ctx, "ABCD1234")

				return err
			},
		},
		{
			description: "authenticating a public key",
			method:      "POST",
			path:        "/api/auth/ssh",
			call: func(ctx context.Context, cli Client) error {
				_, err := cli.AuthPublicKey(ctx, &models.PublicKeyAuthRequest{Fingerprint: "fingerprint", Data: "data"}, "token")

				return err
			},
		},
	}

	timings := []struct {
		description         string
		cancelWhileAnswered bool
	}{
		{description: "while the server answers", cancelWhileAnswered: true},
		{description: "while waiting to retry", cancelWhileAnswered: false},
	}

	for _, test := range tests {
		for _, timing := range timings {
			t.Run(test.description+" cancelled "+timing.description, func(t *testing.T) {
				cli, err := NewClient("https://www.cloud.shellhub.io/")
				require.NoError(t, err)

				client, ok := cli.(*client)
				require.True(t, ok)

				mock.ActivateNonDefault(client.http.GetClient())
				defer mock.DeactivateAndReset()

				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()

				answered := make(chan struct{}, 1)
				mock.RegisterResponder(test.method, test.path, func(*http.Request) (*http.Response, error) {
					if timing.cancelWhileAnswered {
						cancel()
					}

					answered <- struct{}{}

					return mock.NewStringResponse(http.StatusServiceUnavailable, ""), nil
				})

				returned := make(chan error, 1)
				go func() { returned <- test.call(ctx, cli) }()

				<-answered
				cancel()

				select {
				case err := <-returned:
					require.ErrorIs(t, err, context.Canceled)
				case <-time.After(2 * time.Second):
					t.Fatal("the call kept retrying after its context ended")
				}
			})
		}
	}
}
