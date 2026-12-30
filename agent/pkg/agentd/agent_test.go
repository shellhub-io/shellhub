package agentd

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/shellhub-io/shellhub/agent/pkg/keygen"
	"github.com/shellhub-io/shellhub/agent/pkg/sysinfo"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	client_mocks "github.com/shellhub-io/shellhub/pkg/api/client/mocks"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/validator"
	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func ExampleNewAgentWithConfig() {
	_, err := NewAgentWithConfig(&Config{
		ServerAddress: "http://localhost:80",
		TenantID:      "00000000-0000-4000-0000-000000000000",
		PrivateKey:    "./shellhub.key",
	}, new(HostMode))
	if err != nil {
		panic(err)
	}
}

func ExampleNewAgent() {
	_, err := NewAgent("http://localhost:80", "00000000-0000-4000-0000-000000000000", "./shellhub.key", new(HostMode))
	if err != nil {
		panic(err)
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	t.Parallel()

	privateKey := filepath.Join(t.TempDir(), "shellhub.key")

	corruptedTenantKey := filepath.Join(t.TempDir(), "shellhub.key")
	require.NoError(t, PersistTenant(TenantFilePath(corruptedTenantKey), "not-a-uuid"))

	type expected struct {
		cfg    *Config
		fields map[string]any
		err    error
	}

	tests := []struct {
		description string
		values      map[string]string
		expected    expected
	}{
		{
			description: "fail to load the environment variables when required ones are not set",
			values:      map[string]string{},
			expected: expected{
				cfg:    nil,
				fields: nil,
				err:    envs.ErrParseWithPrefix,
			},
		},
		{
			description: "fail to load the environment variables when one required values is empty",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "http://localhost",
				"SHELLHUB_PRIVATE_KEY":    "",
			},
			expected: expected{
				cfg: nil,
				fields: map[string]any{
					"PrivateKey": "required",
				},
				err: validator.ErrStructureInvalid,
			},
		},
		{
			description: "fail to load the environment variables when required values are empty",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "",
				"SHELLHUB_PRIVATE_KEY":    "",
			},
			expected: expected{
				cfg: nil,
				fields: map[string]any{
					"ServerAddress": "required",
					"PrivateKey":    "required",
				},
				err: validator.ErrStructureInvalid,
			},
		},
		{
			description: "fail to load the environment variables when the tenant is not a uuid",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "http://localhost",
				"SHELLHUB_TENANT_ID":      "1c462afa-e4b6-41a5-ba54-7236a177O466",
				"SHELLHUB_PRIVATE_KEY":    privateKey,
			},
			expected: expected{
				cfg: nil,
				fields: map[string]any{
					"TenantID": "uuid",
				},
				err: validator.ErrStructureInvalid,
			},
		},
		{
			description: "fail to load the environment variables when the persisted tenant is not a uuid, naming its file",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "http://localhost",
				"SHELLHUB_PRIVATE_KEY":    corruptedTenantKey,
			},
			expected: expected{
				cfg: nil,
				fields: map[string]any{
					TenantFilePath(corruptedTenantKey): "uuid",
				},
				err: validator.ErrStructureInvalid,
			},
		},
		{
			description: "success to load the environmental variables",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "http://localhost",
				"SHELLHUB_TENANT_ID":      "1c462afa-e4b6-41a5-ba54-7236a1770466",
				"SHELLHUB_PRIVATE_KEY":    privateKey,
			},
			expected: expected{
				cfg: &Config{
					ServerAddress:     "http://localhost",
					TenantID:          "1c462afa-e4b6-41a5-ba54-7236a1770466",
					TenantOrigin:      TenantFromEnvironment,
					PrivateKey:        privateKey,
					KeepAliveInterval: 30,
					TransportVersion:  TransportV2,
					Containers:        true,
				},
				fields: nil,
				err:    nil,
			},
		},
		{
			description: "ignore the retired max retry connection timeout whatever its value",
			values: map[string]string{
				"SHELLHUB_SERVER_ADDRESS":               "http://localhost",
				"SHELLHUB_PRIVATE_KEY":                  privateKey,
				"SHELLHUB_MAX_RETRY_CONNECTION_TIMEOUT": "5",
			},
			expected: expected{
				cfg: &Config{
					ServerAddress:     "http://localhost",
					PrivateKey:        privateKey,
					KeepAliveInterval: 30,
					TransportVersion:  TransportV2,
					Containers:        true,
				},
				fields: nil,
				err:    nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			t.Parallel()

			cfg, fields, err := LoadConfigFromEnv(envs.Map(test.values))
			assert.Equal(t, test.expected.cfg, cfg)
			assert.Equal(t, test.expected.fields, fields)
			assert.ErrorIs(t, err, test.expected.err)
		})
	}
}

func TestNewAgent(t *testing.T) {
	agent, err := NewAgent("http://localhost:80", "00000000-0000-4000-0000-000000000000", "./shellhub.key", new(HostMode))

	require.NoError(t, err)
	assert.Equal(t, TransportV2, agent.config.TransportVersion)
}

func TestNewAgentWithConfig(t *testing.T) {
	t.Setenv(AllowInsecureServerEnv, "")

	type expected struct {
		agent *Agent
		err   error
	}

	config := &Config{
		ServerAddress:    "http://localhost",
		TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
		PrivateKey:       "/tmp/shellhub.key",
		TransportVersion: TransportV2,
	}

	tests := []struct {
		description string
		config      *Config
		mode        Mode
		expected    expected
	}{
		{
			description: "fail when server address is empty",
			config: &Config{
				ServerAddress: "",
			},
			mode: new(HostMode),
			expected: expected{
				agent: nil,
				err:   ErrNewAgentWithConfigEmptyServerAddress,
			},
		},
		{
			description: "fail when server address is invalid",
			config: &Config{
				ServerAddress: "invalid_url",
			},
			mode: new(HostMode),
			expected: expected{
				agent: nil,
				err:   ErrNewAgentWithConfigInvalidServerAddress,
			},
		},
		{
			description: "fail when server address is plain http and not loopback",
			config: &Config{
				ServerAddress: "http://shellhub.example.com",
			},
			mode: new(HostMode),
			expected: expected{
				agent: nil,
				err:   ErrPlaintextServerAddress,
			},
		},
		{
			description: "fail when private key is empty",
			config: &Config{
				ServerAddress: "http://localhost",
				TenantID:      "",
				PrivateKey:    "",
			},
			mode: new(HostMode),
			expected: expected{
				agent: nil,
				err:   ErrNewAgentWithConfigEmptyPrivateKey,
			},
		},
		{
			description: "fail when mode is nil",
			config: &Config{
				ServerAddress:    "http://localhost",
				TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
				PrivateKey:       "/tmp/shellhub.key",
				TransportVersion: TransportV2,
			},
			mode: nil,
			expected: expected{
				agent: nil,
				err:   ErrNewAgentWithConfigNilMode,
			},
		},
		{
			description: "fail when transport version is unsupported",
			config: &Config{
				ServerAddress:    "http://localhost",
				TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
				PrivateKey:       "/tmp/shellhub.key",
				TransportVersion: 0,
			},
			mode: new(HostMode),
			expected: expected{
				agent: nil,
				err:   ErrNewAgentWithConfigUnsupportedTransportVersion,
			},
		},
		{
			description: "success to create agent with transport version 1",
			config: &Config{
				ServerAddress:    "http://localhost",
				TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
				PrivateKey:       "/tmp/shellhub.key",
				TransportVersion: TransportV1,
			},
			mode: new(HostMode),
			expected: expected{
				agent: &Agent{
					config: &Config{
						ServerAddress:    "http://localhost",
						TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
						PrivateKey:       "/tmp/shellhub.key",
						TransportVersion: TransportV1,
					},
					mode: new(HostMode),
				},
				err: nil,
			},
		},
		{
			description: "success to create agent with config",
			config:      config,
			mode:        new(HostMode),
			expected: expected{
				agent: &Agent{
					config: config,
					mode:   new(HostMode),
				},
				err: nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			agent, err := NewAgentWithConfig(test.config, test.mode)

			assert.Equal(t, test.expected.agent, agent)
			assert.ErrorIs(t, err, test.expected.err)
		})
	}
}

func TestAgent_GetInfo(t *testing.T) {
	clientMocks := new(client_mocks.MockClient)

	type expected struct {
		info *models.Info
		err  error
	}

	agent := &Agent{
		cli:    clientMocks,
		config: &Config{Version: "latest"},
	}

	err := errors.New("")

	tests := []struct {
		description   string
		requiredMocks func()
		expected      expected
	}{
		{
			description: "fail to get the server info",
			requiredMocks: func() {
				clientMocks.On("GetInfo", "latest").Return(nil, err).Once()
			},
			expected: expected{
				info: nil,
				err:  err,
			},
		},
		{
			description: "success to get the server info",
			requiredMocks: func() {
				clientMocks.On("GetInfo", "latest").Return(&models.Info{
					Version: "latest",
				}, nil).Once()
			},
			expected: expected{
				info: &models.Info{
					Version: "latest",
				},
				err: nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			test.requiredMocks()

			info, err := agent.GetInfo()

			assert.Equal(t, test.expected.info, info)
			assert.ErrorIs(t, err, test.expected.err)
		})
	}
}

func TestAgent_loadDeviceInfo_BrokenOSRelease(t *testing.T) {
	tests := []struct {
		description string
		setup       func(t *testing.T, path string)
		expected    *models.DeviceInfo
	}{
		{
			description: "skips a malformed line and keeps the rest",
			setup: func(t *testing.T, path string) {
				t.Helper()

				require.NoError(t, os.WriteFile(path, []byte("ID=debian\nPRETTY_NAME=\"Debian GNU/Linux 12\n"), 0o600))
			},
			expected: &models.DeviceInfo{ID: "debian", PrettyName: "Linux", Version: "latest", Platform: "native", Arch: runtime.GOARCH},
		},
		{
			description: "reports a generic Linux when the file cannot be read",
			setup: func(t *testing.T, path string) {
				t.Helper()

				require.NoError(t, os.Mkdir(path, 0o750))
			},
			expected: &models.DeviceInfo{ID: "linux", PrettyName: "Linux", Version: "latest", Platform: "native", Arch: runtime.GOARCH},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(root, "etc"), 0o750))
			test.setup(t, filepath.Join(root, "etc", "os-release"))

			previous := sysinfo.OSReleaseRoot
			sysinfo.OSReleaseRoot = root
			t.Cleanup(func() { sysinfo.OSReleaseRoot = previous })

			cli := new(client_mocks.MockClient)
			cli.On("Proxy").Return(nil)

			agent := &Agent{
				cli:    cli,
				mode:   new(HostMode),
				config: &Config{Version: "latest", Platform: "native"},
			}

			require.NoError(t, agent.loadDeviceInfo(t.Context()))
			assert.Equal(t, test.expected, agent.Info)
		})
	}
}

func TestAgent_probeServerInfo(t *testing.T) {
	type expected struct {
		serverInfo *models.Info
		err        error
	}

	failure := errors.New("the server could not be reached")

	tests := []struct {
		description   string
		requiredMocks func(cli *client_mocks.MockClient)
		expected      expected
	}{
		{
			description: "leaves the server info unset when the probe fails",
			requiredMocks: func(cli *client_mocks.MockClient) {
				cli.On("GetInfo", "latest").Return(nil, failure).Once()
			},
			expected: expected{
				serverInfo: nil,
				err:        failure,
			},
		},
		{
			description: "stores the server info when the probe succeeds",
			requiredMocks: func(cli *client_mocks.MockClient) {
				cli.On("GetInfo", "latest").Return(&models.Info{Version: "latest"}, nil).Once()
			},
			expected: expected{
				serverInfo: &models.Info{Version: "latest"},
				err:        nil,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli := new(client_mocks.MockClient)
			test.requiredMocks(cli)

			agent := &Agent{
				cli:    cli,
				config: &Config{Version: "latest"},
			}

			require.ErrorIs(t, agent.probeServerInfo(), test.expected.err)
			assert.Equal(t, test.expected.serverInfo, agent.serverInfo)
		})
	}
}

func TestAgent_ensurePrivateKey_PathContainment(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()

	tests := []struct {
		description string
		privateKey  string
		wantErr     error
	}{
		{
			description: "valid absolute path with no traversal",
			privateKey:  baseDir + "/device.key",
			wantErr:     nil,
		},
		{
			description: "path traversal via raw .. sequence",
			privateKey:  baseDir + "/../escaped.key",
			wantErr:     keygen.ErrPathTraversal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			t.Parallel()

			a := &Agent{config: &Config{PrivateKey: tt.privateKey}}
			err := a.ensurePrivateKey()

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestAgent_readKey_PathContainment(t *testing.T) {
	t.Parallel()

	baseDir := t.TempDir()
	keyPath := baseDir + "/device.key"
	require.NoError(t, keygen.GeneratePrivateKey(keyPath))

	tests := []struct {
		description string
		privateKey  string
		wantErr     error
	}{
		{
			description: "valid absolute path with no traversal",
			privateKey:  keyPath,
			wantErr:     nil,
		},
		{
			description: "path traversal via raw .. sequence",
			privateKey:  baseDir + "/../escaped.key",
			wantErr:     keygen.ErrPathTraversal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			t.Parallel()

			a := &Agent{config: &Config{PrivateKey: tt.privateKey}}
			err := a.readKey()

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestConfigHasNamespaceCredential(t *testing.T) {
	tests := []struct {
		description string
		config      *Config
		expected    bool
	}{
		{
			description: "has none when neither a tenant nor a provisioning key is set",
			config:      &Config{},
			expected:    false,
		},
		{
			description: "has one when the provisioning key is the only credential",
			config:      &Config{ProvisioningKey: "00000000-0000-4000-0000-000000000000"},
			expected:    true,
		},
		{
			description: "has one when the tenant is the only credential",
			config:      &Config{TenantID: "00000000-0000-4000-0000-000000000000"},
			expected:    true,
		},
		{
			description: "has one when both are set, the key governing acceptance rather than enrollment",
			config: &Config{
				TenantID:        "00000000-0000-4000-0000-000000000000",
				ProvisioningKey: "11111111-1111-4111-1111-111111111111",
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.config.HasNamespaceCredential())
		})
	}
}

func TestAgentAuthorizeRequiresANamespaceCredential(t *testing.T) {
	agent := &Agent{config: &Config{}}

	assert.Equal(t, ErrAuthorizeNoNamespaceCredential, agent.Authorize(context.Background()))
}

func TestNextPingInterval(t *testing.T) {
	tests := []struct {
		description string
		base        time.Duration
		lowest      time.Duration
		highest     time.Duration
	}{
		{
			description: "spreads the default interval between 8 and 12 minutes",
			base:        10 * time.Minute,
			lowest:      8 * time.Minute,
			highest:     12 * time.Minute,
		},
		{
			description: "spreads a custom interval by the same proportion",
			base:        time.Minute,
			lowest:      48 * time.Second,
			highest:     72 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			const draws = 10000
			var sum time.Duration
			var below, above int
			for range draws {
				interval := nextPingInterval(tt.base)

				require.GreaterOrEqual(t, interval, tt.lowest)
				require.LessOrEqual(t, interval, tt.highest)

				sum += interval
				if interval < tt.base {
					below++
				} else if interval > tt.base {
					above++
				}
			}

			assert.Positive(t, below)
			assert.Positive(t, above)
			assert.InDelta(t, float64(tt.base), float64(sum/draws), float64(tt.base)/100)
		})
	}
}

func TestLoadConfigFromEnvTurnsContainersOff(t *testing.T) {
	cfg, _, err := LoadConfigFromEnv(envs.Map(map[string]string{
		"SHELLHUB_SERVER_ADDRESS": "http://localhost",
		"SHELLHUB_TENANT_ID":      "1c462afa-e4b6-41a5-ba54-7236a1770466",
		"SHELLHUB_PRIVATE_KEY":    filepath.Join(t.TempDir(), "shellhub.key"),
		"SHELLHUB_CONTAINERS":     "false",
	}))
	require.NoError(t, err)

	assert.False(t, cfg.Containers)
}

func TestLoadConfigFromEnvRecordsTenantOrigin(t *testing.T) {
	const tenant = "1c462afa-e4b6-41a5-ba54-7236a1770466"

	tests := []struct {
		description string
		envTenant   string
		fileTenant  string
		expected    TenantOrigin
	}{
		{
			description: "no tenant anywhere leaves the origin unset",
			expected:    TenantFromNowhere,
		},
		{
			description: "a tenant from the environment is attributed to it",
			envTenant:   tenant,
			expected:    TenantFromEnvironment,
		},
		{
			description: "a tenant read from the file is attributed to the file",
			fileTenant:  tenant,
			expected:    TenantFromFile,
		},
		{
			description: "the environment wins, and keeps its own attribution",
			envTenant:   tenant,
			fileTenant:  "00000000-0000-4000-0000-000000000000",
			expected:    TenantFromEnvironment,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			key := filepath.Join(t.TempDir(), "shellhub.key")
			if test.fileTenant != "" {
				require.NoError(t, PersistTenant(TenantFilePath(key), test.fileTenant))
			}

			values := map[string]string{
				"SHELLHUB_SERVER_ADDRESS": "http://localhost",
				"SHELLHUB_PRIVATE_KEY":    key,
			}
			if test.envTenant != "" {
				values["SHELLHUB_TENANT_ID"] = test.envTenant
			}

			cfg, _, err := LoadConfigFromEnv(envs.Map(values))
			require.NoError(t, err)
			assert.Equal(t, test.expected, cfg.TenantOrigin)
		})
	}
}

func TestAuthorizeNamesTheCredentialItWasRefusedFor(t *testing.T) {
	refused := errors.New("namespace not found")

	tests := []struct {
		description string
		config      *Config
		expected    string
	}{
		{
			description: "a tenant an operator supplied names the variable it came from",
			config: &Config{
				TenantID:     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin: TenantFromEnvironment,
			},
			expected: "SHELLHUB_TENANT_ID",
		},
		{
			description: "a tenant left by a previous pairing names the file holding it",
			config: &Config{
				TenantID:     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin: TenantFromFile,
				PrivateKey:   "/etc/shellhub.key",
			},
			expected: "/etc/shellhub.key.tenant",
		},
		{
			description: "a tenant an embedder set without an origin is still named",
			config: &Config{
				TenantID: "1c462afa-e4b6-41a5-ba54-7236a1770466",
			},
			expected: "the tenant 1c462afa-e4b6-41a5-ba54-7236a1770466",
		},
		{
			description: "a provisioning key is named rather than the tenant it would have resolved",
			config: &Config{
				ProvisioningKey: "a-key",
			},
			expected: "provisioning key",
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli := new(client_mocks.MockClient)
			cli.On("AuthDevice", mock.Anything, mock.Anything, mock.Anything).Return(nil, refused).Once()

			key, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)

			agent := &Agent{
				cli:      cli,
				config:   test.config,
				key:      key,
				Info:     new(models.DeviceInfo),
				Identity: &models.DeviceIdentity{MAC: "83:18:77:25:78:0d"},
			}

			err = agent.Authorize(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.expected)
			assert.ErrorIs(t, err, refused)
		})
	}
}

func TestCreatePairingSignsWithTheDeviceKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	pending := &models.DevicePairing{Code: "ABCD1234", Status: models.DeviceStatusPending}

	cli := client_mocks.NewMockClient(t)
	cli.On("CreateDevicePairing", mock.Anything, mock.MatchedBy(func(req *models.DevicePairingRequest) bool {
		return req.PublicKey == string(keygen.EncodePublicKeyToPem(&key.PublicKey)) && req.Identity.MAC == "83:18:77:25:78:0d"
	}), key).Return(pending, nil).Once()

	agent := &Agent{
		cli:      cli,
		config:   &Config{PrivateKey: filepath.Join(t.TempDir(), "shellhub.key")},
		key:      key,
		Info:     new(models.DeviceInfo),
		Identity: &models.DeviceIdentity{MAC: "83:18:77:25:78:0d"},
	}

	pairing, err := agent.CreatePairing(context.Background())
	require.NoError(t, err)
	assert.Equal(t, pending, pairing)
}

func TestCreatePairingResumesTheCodeItWasGiven(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	pending := &models.DevicePairing{Code: "ABCD1234", ExpiresIn: 600, Status: models.DeviceStatusPending}
	accepted := &models.DevicePairing{Status: models.DeviceStatusAccepted, TenantID: "tenant1"}

	cases := []struct {
		description string
		held        string
		named       string
		answer      *models.DevicePairing
		kept        string
	}{
		{
			description: "a first pairing names no code and keeps the one it is given",
			named:       "",
			answer:      pending,
			kept:        "ABCD1234",
		},
		{
			description: "a pairing names the code an earlier one kept",
			held:        "ABCD1234",
			named:       "ABCD1234",
			answer:      pending,
			kept:        "ABCD1234",
		},
		{
			description: "an accepted pairing forgets the code it named",
			held:        "ABCD1234",
			named:       "ABCD1234",
			answer:      accepted,
			kept:        "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			privateKey := filepath.Join(t.TempDir(), "shellhub.key")
			if tc.held != "" {
				require.NoError(t, os.WriteFile(PairingCodeFilePath(privateKey), []byte(tc.held+"\n"), 0o600))
			}

			cli := client_mocks.NewMockClient(t)
			cli.On("CreateDevicePairing", mock.Anything, mock.MatchedBy(func(req *models.DevicePairingRequest) bool {
				return req.Code == tc.named
			}), key).Return(tc.answer, nil).Once()

			agent := &Agent{
				cli:      cli,
				config:   &Config{PrivateKey: privateKey},
				key:      key,
				Info:     new(models.DeviceInfo),
				Identity: &models.DeviceIdentity{MAC: "83:18:77:25:78:0d"},
			}

			pairing, err := agent.CreatePairing(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tc.answer, pairing)

			kept, err := readLineFile(PairingCodeFilePath(privateKey))
			require.NoError(t, err)
			assert.Equal(t, tc.kept, kept)
		})
	}
}

func TestAuthorizeNamesAProvisioningKeyAsTheLikelyCauseOfABadRequest(t *testing.T) {
	tests := []struct {
		description string
		config      *Config
		expected    string
	}{
		{
			description: "a provisioning key the server answers with bad request is named as not accepted",
			config:      &Config{ProvisioningKey: "a-key"},
			expected:    "the server did not accept the device, most likely because of the provisioning key",
		},
		{
			description: "a provisioning key sent beside a tenant is still the one named, as the server checks it",
			config: &Config{
				TenantID:        "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin:    TenantFromFile,
				ProvisioningKey: "a-key",
			},
			expected: "the server did not accept the device, most likely because of the provisioning key",
		},
		{
			description: "a tenant the server answers with bad request keeps naming the tenant",
			config: &Config{
				TenantID:     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin: TenantFromEnvironment,
			},
			expected: "failed to authorize device with the tenant 1c462afa-e4b6-41a5-ba54-7236a1770466 from SHELLHUB_TENANT_ID",
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			cli := new(client_mocks.MockClient)
			cli.On("AuthDevice", mock.Anything, mock.Anything, mock.Anything).Return(nil, client.ErrBadRequest).Once()

			key, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)

			agent := &Agent{
				cli:      cli,
				config:   test.config,
				key:      key,
				Info:     new(models.DeviceInfo),
				Identity: &models.DeviceIdentity{MAC: "83:18:77:25:78:0d"},
			}

			err = agent.Authorize(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.expected)
			assert.ErrorIs(t, err, client.ErrBadRequest)
		})
	}
}

func TestCredentialFieldsUseTheFieldNamesAFatalRefusalLogs(t *testing.T) {
	tests := []struct {
		description string
		config      *Config
		expected    log.Fields
	}{
		{
			description: "a tenant an operator supplied names its origin",
			config: &Config{
				TenantID:     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin: TenantFromEnvironment,
			},
			expected: log.Fields{
				"tenant_id":     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				"tenant_origin": TenantFromEnvironment,
			},
		},
		{
			description: "a tenant left by a previous pairing names the file holding it",
			config: &Config{
				TenantID:     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				TenantOrigin: TenantFromFile,
				PrivateKey:   "/etc/shellhub.key",
			},
			expected: log.Fields{
				"tenant_id":     "1c462afa-e4b6-41a5-ba54-7236a1770466",
				"tenant_origin": TenantFromFile,
				"tenant_file":   "/etc/shellhub.key.tenant",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			assert.Equal(t, test.expected, test.config.CredentialFields())
		})
	}
}

func TestInvalidConfigMessagesNamesTheEnvironmentVariable(t *testing.T) {
	cases := []struct {
		description string
		fields      map[string]any
		expected    []string
	}{
		{
			description: "names the variable and spells out the rule",
			fields:      map[string]any{"TenantID": "uuid"},
			expected:    []string{"SHELLHUB_TENANT_ID must be a UUID"},
		},
		{
			description: "reports a missing required variable",
			fields:      map[string]any{"ServerAddress": "required"},
			expected:    []string{"SHELLHUB_SERVER_ADDRESS is required"},
		},
		{
			description: "reports a value outside its range",
			fields:      map[string]any{"KeepAliveInterval": "max"},
			expected:    []string{"SHELLHUB_KEEPALIVE_INTERVAL is out of range"},
		},
		{
			description: "orders the messages so a run is reproducible",
			fields:      map[string]any{"TenantID": "uuid", "ServerAddress": "required"},
			expected: []string{
				"SHELLHUB_SERVER_ADDRESS is required",
				"SHELLHUB_TENANT_ID must be a UUID",
			},
		},
		{
			description: "falls back to the field name when it reads no environment variable",
			fields:      map[string]any{"Version": "required"},
			expected:    []string{"Version is required"},
		},
		{
			description: "names a persisted tenant's file as the setting to fix",
			fields:      map[string]any{"/etc/shellhub.key.tenant": "uuid"},
			expected:    []string{"/etc/shellhub.key.tenant must be a UUID"},
		},
		{
			description: "falls back to the rule's name when it has no plain wording",
			fields:      map[string]any{"TenantID": "startswith"},
			expected:    []string{"SHELLHUB_TENANT_ID is invalid (startswith)"},
		},
		{
			description: "reports nothing when nothing failed",
			fields:      nil,
			expected:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.Equal(t, tc.expected, InvalidConfigMessages[Config](tc.fields))
		})
	}
}

func TestValidateServerAddress(t *testing.T) {
	tests := []struct {
		description   string
		address       string
		allowInsecure bool
		expected      error
	}{
		{description: "refuses an empty address", address: "", expected: ErrNewAgentWithConfigEmptyServerAddress},
		{description: "refuses a relative address", address: "shellhub.example.com", expected: ErrNewAgentWithConfigInvalidServerAddress},
		{description: "refuses an address with no scheme or host", address: "/shellhub", expected: ErrNewAgentWithConfigInvalidServerAddress},
		{description: "refuses an http host name", address: "http://shellhub.example.com", expected: ErrPlaintextServerAddress},
		{description: "refuses an http address", address: "http://192.0.2.10:8080", expected: ErrPlaintextServerAddress},
		{description: "refuses an upper-case http scheme", address: "HTTP://shellhub.example.com", expected: ErrPlaintextServerAddress},
		{description: "refuses a host name that starts like a loopback address", address: "http://127.example.com", expected: ErrPlaintextServerAddress},
		{description: "refuses a host name that ends like localhost", address: "http://evil-localhost", expected: ErrPlaintextServerAddress},
		{description: "accepts https", address: "https://shellhub.example.com", expected: nil},
		{description: "accepts localhost", address: "http://localhost", expected: nil},
		{description: "accepts an upper-case localhost", address: "http://LOCALHOST:8080", expected: nil},
		{description: "accepts a name under localhost", address: "http://shellhub.localhost", expected: nil},
		{description: "accepts an IPv4 loopback address", address: "http://127.0.0.1:8080", expected: nil},
		{description: "accepts the IPv6 loopback address", address: "http://[::1]:8080", expected: nil},
		{description: "accepts an http host name when insecure is allowed", address: "http://shellhub.example.com", allowInsecure: true, expected: nil},
		{description: "still refuses an empty address when insecure is allowed", address: "", allowInsecure: true, expected: ErrNewAgentWithConfigEmptyServerAddress},
		{description: "still refuses a relative address when insecure is allowed", address: "shellhub.example.com", allowInsecure: true, expected: ErrNewAgentWithConfigInvalidServerAddress},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			assert.ErrorIs(t, ValidateServerAddress(test.address, test.allowInsecure), test.expected)
		})
	}
}

func TestValidateServerAddressWarnsWhenItAllowsPlainHTTP(t *testing.T) {
	hook := logtest.NewGlobal()
	t.Cleanup(hook.Reset)

	require.NoError(t, ValidateServerAddress("http://shellhub.example.com", true))

	entry := hook.LastEntry()
	require.NotNil(t, entry)
	assert.Equal(t, log.WarnLevel, entry.Level)
	assert.Contains(t, entry.Message, AllowInsecureServerEnv)
	assert.Equal(t, "http://shellhub.example.com", entry.Data["server_address"])
}

func TestValidateServerAddressLogsNothingForHTTPSOrLoopbackWhenInsecureIsAllowed(t *testing.T) {
	tests := []struct {
		description string
		address     string
	}{
		{description: "https", address: "https://shellhub.example.com"},
		{description: "localhost", address: "http://localhost"},
		{description: "an IPv4 loopback address", address: "http://127.0.0.1:8080"},
		{description: "the IPv6 loopback address", address: "http://[::1]:8080"},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			hook := logtest.NewGlobal()
			t.Cleanup(hook.Reset)

			require.NoError(t, ValidateServerAddress(test.address, true))
			assert.Empty(t, hook.AllEntries())
		})
	}
}

func TestInsecureServerAllowed(t *testing.T) {
	tests := []struct {
		description string
		value       string
		expected    bool
	}{
		{description: "is off when unset", value: "", expected: false},
		{description: "is on for true", value: "true", expected: true},
		{description: "is on for an upper-case TRUE", value: "TRUE", expected: true},
		{description: "is off for 1", value: "1", expected: false},
		{description: "is off for false", value: "false", expected: false},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			t.Setenv(AllowInsecureServerEnv, test.value)

			assert.Equal(t, test.expected, InsecureServerAllowed())
		})
	}
}

func TestNewAgentWithConfigAcceptsPlainHTTPWhenTheEnvironmentAllowsIt(t *testing.T) {
	t.Setenv(AllowInsecureServerEnv, "true")

	agent, err := NewAgentWithConfig(&Config{
		ServerAddress:    "http://shellhub.example.com",
		TenantID:         "1c462afa-e4b6-41a5-ba54-7236a1770466",
		PrivateKey:       "/tmp/shellhub.key",
		TransportVersion: TransportV2,
	}, new(HostMode))

	require.NoError(t, err)
	assert.Equal(t, "http://shellhub.example.com", agent.config.ServerAddress)
}
