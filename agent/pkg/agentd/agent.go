// Package agentd provides packages and functions to create a new ShellHub Agent instance.
//
// The ShellHub Agent is a lightweight software component that runs the device and provide communication between the
// device and ShellHub's server. Its main role is to provide a reserve SSH server always connected to the ShellHub
// server, allowing SSH connections to be established to the device even when it is behind a firewall or NAT.
//
// This package provides a simple API to create a new agent instance and start the communication with the server. The
// agent will automatically connect to the server and start listening for incoming connections. Once connected, the
// agent will also automatically reconnect to the server if the connection is lost.
//
// The update process isn't handled by this package. This feature is provided by its main implementation in
// [ShellHub Agent]. Check the [ShellHub Agent] documentation for more information.
//
// # Example:
//
// Creates the agent configuration with the minimum required fields:
//
//	func main() {
//	    cfg := Config{
//	        ServerAddress: "http://localhost:80",
//	        TenantID:      "00000000-0000-4000-0000-000000000000",
//	        PrivateKey:    "/tmp/shellhub.key",
//	    }
//
//	    ctx := context.Background()
//	    ag, err := NewAgentWithConfig(&cfg, new(HostMode))
//	    if err != nil {
//	        panic(err)
//	    }
//
//	    if err := ag.Initialize(ctx); err != nil {
//	        panic(err)
//	    }
//
//	    ag.Listen(ctx)
//	}
//
// # Embedding the agent
//
// This package is meant to be importable so the agent can run in-process inside another Go
// program (for example, ShellHub Desktop). Note that the agent's go.mod replaces
// github.com/gliderlabs/ssh with github.com/shellhub-io/ssh (a fork). Go ignores replace
// directives from non-main modules, so any program embedding this package must replicate that
// same replace directive in its own go.mod.
//
// [ShellHub Agent]: https://github.com/shellhub-io/shellhub/tree/master/agent
package agentd

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/pkg/errors"
	"github.com/shellhub-io/shellhub/agent/pkg/containers"
	"github.com/shellhub-io/shellhub/agent/pkg/keygen"
	"github.com/shellhub-io/shellhub/agent/pkg/sysinfo"
	"github.com/shellhub-io/shellhub/agent/pkg/tunnel"
	"github.com/shellhub-io/shellhub/agent/server"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/connectivity"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/pkg/validator"
	log "github.com/sirupsen/logrus"
)

// Config provides the configuration for the agent service.
type Config struct {
	// Set the ShellHub Cloud server address the agent will use to connect.
	// This is required.
	ServerAddress string `env:"SERVER_ADDRESS,required" validate:"required"`

	// Specify the path to the device private key.
	// If not provided, the agent will generate a new one.
	// This is required.
	PrivateKey string `env:"PRIVATE_KEY,required" validate:"required"`

	// Sets the account tenant id used during communication to associate the
	// device to a specific tenant.
	//
	// It is optional: when empty (and no tenant was persisted from a previous
	// pairing), the agent boots into pairing mode and waits for a user to
	// accept it into a namespace, learning the tenant from the server.
	TenantID string `env:"TENANT_ID" validate:"omitempty,uuid"`

	// TenantOrigin records where TenantID came from. It is not read from the environment;
	// [LoadConfigFromEnv] and [Agent.SetTenantID] set it as they resolve the tenant.
	TenantOrigin TenantOrigin

	// ProvisioningKey is a reusable provisioning key handed to the agent at install time (minted from the
	// console's Provisioning Keys page). The key is namespace-scoped, so it enrolls the device on its own:
	// with no TenantID configured the server resolves the namespace from the key, applying the key's
	// mode, tags and ephemeral flag. It may also ride alongside TenantID, which enrolls the same way.
	ProvisioningKey string `env:"PROVISIONING_KEY"`

	// Determine the interval to send the keep alive message to the server. This
	// has a direct impact of the bandwidth used by the device when in idle
	// state. Default is 30 seconds.
	KeepAliveInterval uint32 `env:"KEEPALIVE_INTERVAL,overwrite,default=30"`

	// Set the device preferred hostname. This provides a hint to the server to
	// use this as hostname if it is available.
	PreferredHostname string `env:"PREFERRED_HOSTNAME"`

	// Set the device preferred identity. This provides a hint to the server to
	// use this identity if it is available.
	PreferredIdentity string `env:"PREFERRED_IDENTITY,default="`

	// Stores the password for single-user mode (without root privileges). If not
	// provided, multi-user mode (with root privileges) is enabled by default.
	// NOTE: The password hash could be generated by ```openssl passwd```.
	SingleUserPassword string `env:"SINGLE_USER_PASSWORD,default=$SIMPLE_USER_PASSWORD"`

	// SimpleUserPassword exists due to a typo on the environmental variable that stores the password for single user
	// mode that was wrongly named `SIMPLE_USER_PASSWORD` instead of `SINGLE_USER_PASSWORD`, and willing to keep the
	// compatibility, this new variable was created.
	SimpleUserPassword string `env:"SIMPLE_USER_PASSWORD"`

	// TransportVersion specifies the version of the agent transport protocol to use.
	// Version 1 uses HTTP-based revdial, version 2 uses yamux multiplexing with multistream.
	// Supported values are 1 and 2. Default is 2.
	TransportVersion int `env:"TRANSPORT_VERSION,default=2"`

	// Containers lets the server reach the device's Docker Engine for the people the namespace's
	// policies give containers to. It is on unless SHELLHUB_CONTAINERS is false, and off for an
	// embedder that builds the configuration itself and leaves it out.
	Containers bool `env:"CONTAINERS,default=true"`

	// Version is the agent version reported to the server and embedded in the device info.
	// The CLI injects the value set at build time via `-ldflags -X main.AgentVersion=...`.
	// Embedders must set it explicitly.
	Version string

	// Platform identifies the platform the agent is running on, such as "native" or "docker".
	// The CLI injects the value detected at build time; embedders set it explicitly.
	Platform string

	// SFTPServerCommand is the command line a session's login shell runs to serve SFTP, as
	// sshd's Subsystem names sftp-server. When empty the agent runs its own binary with the
	// "sftp" subcommand. An embedding program, whose binary is not the agent's, must name a
	// program that serves SFTP on its standard input and output.
	SFTPServerCommand string
}

// HasNamespaceCredential reports whether the configuration carries something naming the namespace
// the device enrolls into: a tenant ID, or a provisioning key, which is namespace-scoped and so resolves
// one on its own. A configuration with neither has to pair, the only path that waits on a user.
func (c *Config) HasNamespaceCredential() bool {
	return c.TenantID != "" || c.ProvisioningKey != ""
}

func (c *Config) usesProvisioningKey() bool {
	return c.TenantID == "" && c.ProvisioningKey != ""
}

func (c *Config) credential() string {
	if c.usesProvisioningKey() {
		return "the provisioning key"
	}

	if c.TenantID == "" {
		return "no namespace credential"
	}

	switch c.TenantOrigin {
	case TenantFromEnvironment:
		return fmt.Sprintf("the tenant %s from %sTENANT_ID", c.TenantID, envPrefix)
	case TenantFromFile:
		return fmt.Sprintf("the tenant %s persisted at %s", c.TenantID, TenantFilePath(c.PrivateKey))
	case TenantFromPairing:
		return fmt.Sprintf("the tenant %s learned from pairing", c.TenantID)
	default:
		return "the tenant " + c.TenantID
	}
}

// CredentialFields returns the log fields that name the tenant a device enrolls with: tenant_id and
// tenant_origin, plus tenant_file when the tenant was read from the persisted file. The agent's
// client logs them on every retry, so a line about the same refusal uses the same names.
func (c *Config) CredentialFields() log.Fields {
	fields := log.Fields{
		"tenant_id":     c.TenantID,
		"tenant_origin": c.TenantOrigin,
	}

	if c.TenantOrigin == TenantFromFile {
		fields["tenant_file"] = TenantFilePath(c.PrivateKey)
	}

	return fields
}

// LoadConfigFromEnv reads the agent's configuration from the SHELLHUB_-prefixed variables backend
// holds. The .env file next to the binary, when one is present, fills the process environment
// first, so it reaches backend only when backend is [envs.OS].
//
// It returns envs.ErrParseWithPrefix, joined with the cause, when backend does not parse, and
// validator.ErrStructureInvalid, with the invalid fields as the second value, when the parsed
// config fails validation. On success the second value is nil. A persisted tenant that fails is keyed
// by its file's path rather than by TenantID, because the file is what the operator has to fix.
func LoadConfigFromEnv(backend envs.Backend) (*Config, map[string]any, error) {
	applyEnvFileFallback(defaultEnvFilePath)

	cfg, err := envs.ParseWithPrefix[Config](backend, envPrefix)
	if err != nil {
		log.Error("failed to parse the configuration")

		return nil, nil, err
	}

	if cfg.TenantID != "" {
		cfg.TenantOrigin = TenantFromEnvironment
	}

	if persisted, err := ReadPersistedTenant(TenantFilePath(cfg.PrivateKey)); err == nil && persisted != "" {
		switch {
		case cfg.TenantID == "":
			cfg.TenantID = persisted
			cfg.TenantOrigin = TenantFromFile
		case cfg.TenantID != persisted:
			log.WithFields(log.Fields{
				"env_tenant":       cfg.TenantID,
				"persisted_tenant": persisted,
			}).Warn("tenant from environment overrides the tenant persisted by pairing")
		}
	}

	if fields, err := validator.New().StructWithFields(cfg); err != nil {
		if rule, invalid := fields["TenantID"]; invalid && cfg.TenantOrigin == TenantFromFile {
			delete(fields, "TenantID")
			fields[TenantFilePath(cfg.PrivateKey)] = rule
		}

		return nil, fields, err
	}

	return cfg, nil, nil
}

const envPrefix = "SHELLHUB_"

// FatalInvalidConfig reports every invalid setting in fields by the environment variable an
// operator sets, then exits the process. T is the configuration the fields came from. It does not
// return.
func FatalInvalidConfig[T any](fields map[string]any, err error) {
	for _, message := range InvalidConfigMessages[T](fields) {
		log.Error(message)
	}

	log.WithError(err).Fatal("Failed to load the configuration from the environment variables")
}

// InvalidConfigMessages turns the field map a configuration loader such as [LoadConfigFromEnv]
// returns into one message per invalid setting, naming the environment variable an operator sets
// rather than the struct field the validator reported. T is the configuration the map came from,
// read for its env tags; a field it does not carry is named as it stands. No value is ever
// included, because some settings are credentials and a log line is not where those belong.
func InvalidConfigMessages[T any](fields map[string]any) []string {
	if len(fields) == 0 {
		return nil
	}

	structure := reflect.TypeFor[T]()
	messages := make([]string, 0, len(fields))

	for field, rule := range fields {
		messages = append(messages, configEnvName(structure, field)+" "+requirementOf(rule))
	}

	sort.Strings(messages)

	return messages
}

func configEnvName(structure reflect.Type, field string) string {
	structField, ok := structure.FieldByName(field)
	if !ok {
		return field
	}

	name, _, _ := strings.Cut(structField.Tag.Get("env"), ",")
	if name == "" {
		return field
	}

	return envPrefix + name
}

func requirementOf(rule any) string {
	switch rule {
	case "required":
		return "is required"
	case "uuid":
		return "must be a UUID"
	case "min", "max":
		return "is out of range"
	default:
		return fmt.Sprintf("is invalid (%v)", rule)
	}
}

// Agent is a device's connection to a ShellHub server: it authenticates, keeps the device
// record current, and serves the SSH sessions the server routes to it.
//
// Use [NewAgentWithConfig] to build one, [Agent.Initialize] to authenticate, and
// [Agent.Listen] to serve.
type Agent struct {
	config     *Config
	key        *rsa.PrivateKey
	Identity   *models.DeviceIdentity
	Info       *models.DeviceInfo
	authData   *models.DeviceAuthResponse
	cli        client.Client
	serverInfo *models.Info
	server     *server.Server
	listening  chan bool
	closed     atomic.Bool
	mode       Mode
	listener   atomic.Pointer[net.Listener]
	logger     *log.Entry
	authMu     sync.Mutex
	tenantMu   sync.RWMutex
}

// NewAgent creates a new agent instance, requiring the ShellHub server's address to connect to, the namespace's tenant
// where device own and the path to the private key on the file system.
//
// It builds a minimal [Config], leaving optional fields (including Version and Platform) unset. As a result the device
// is registered with an empty version. Embedders that need to report a version or override other defaults should use
// [NewAgentWithConfig] with a fully populated [Config].
func NewAgent(address string, tenantID string, privateKey string, mode Mode) (*Agent, error) {
	return NewAgentWithConfig(&Config{
		ServerAddress:    address,
		TenantID:         tenantID,
		PrivateKey:       privateKey,
		TransportVersion: TransportV2,
	}, mode)
}

// Reasons [NewAgentWithConfig] rejects a configuration, and why enrolment cannot start.
var (
	ErrNewAgentWithConfigEmptyServerAddress   = errors.New("address is empty")
	ErrNewAgentWithConfigInvalidServerAddress = errors.New("address is invalid")

	// ErrPlaintextServerAddress is returned for a plain http:// server address whose host is not
	// loopback, unless the insecure server is allowed.
	ErrPlaintextServerAddress = errors.New("the server address uses plain http://, so anyone on the network path " +
		"can impersonate the server and get a root shell on this device: serve ShellHub over https://, " +
		"or set " + AllowInsecureServerEnv + "=true to accept that risk")

	ErrNewAgentWithConfigEmptyPrivateKey = errors.New("private key is empty")
	ErrNewAgentWithConfigNilMode         = errors.New("agent's mode is nil")

	ErrNewAgentWithConfigUnsupportedTransportVersion = errors.New("transport version is unsupported")

	ErrAuthorizeNoNamespaceCredential = errors.New("no tenant or provisioning key to enroll with")

	// ErrDeviceRemoved is returned when the server refuses the device because it was removed from
	// its namespace. A device the agent paired goes back to pairing on it; see [Agent.Unpair].
	ErrDeviceRemoved = errors.New("the device was removed from its namespace")

	// ErrTenantFromEnvironment is returned by [Agent.Unpair] when the tenant was configured rather
	// than learned from a pairing, so there is nothing the agent may forget on its own.
	ErrTenantFromEnvironment = errors.New("the tenant comes from the environment")
)

// AllowInsecureServerEnv names the environment variable that, set to true, lets the agent connect
// to a plain http:// server address.
const AllowInsecureServerEnv = "SHELLHUB_ALLOW_INSECURE_SERVER"

// InsecureServerAllowed reports whether the agent's environment sets [AllowInsecureServerEnv] to
// true, in any letter case. It is false when the variable is unset or holds anything else.
func InsecureServerAllowed() bool {
	return strings.EqualFold(os.Getenv(AllowInsecureServerEnv), "true")
}

// ValidateServerAddress checks the address an agent connects to. It returns
// ErrNewAgentWithConfigEmptyServerAddress when address is empty,
// ErrNewAgentWithConfigInvalidServerAddress when it does not parse or names no scheme or host, and
// ErrPlaintextServerAddress when it is http:// and its host is not loopback (localhost, a name
// under .localhost, or a loopback IP), unless allowInsecure is true. Then it logs a warning for that
// address and returns nil.
func ValidateServerAddress(address string, allowInsecure bool) error {
	if address == "" {
		return ErrNewAgentWithConfigEmptyServerAddress
	}

	server, err := url.ParseRequestURI(address)
	if err != nil || server.Scheme == "" || server.Host == "" {
		return ErrNewAgentWithConfigInvalidServerAddress
	}

	if !strings.EqualFold(server.Scheme, "http") || isLoopbackHost(server.Hostname()) {
		return nil
	}

	if !allowInsecure {
		return ErrPlaintextServerAddress
	}

	log.WithField("server_address", address).
		Warn("The server address uses plain http://, allowed by " + AllowInsecureServerEnv + ": anyone on the " +
			"network path can impersonate the server and get a root shell on this device")

	return nil
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// NewAgentWithConfig creates a new agent instance with all configurations.
//
// The tenant may be empty at this point: a tenant-less agent can run [Agent.Setup]
// and pair interactively, but [Agent.Authorize] requires a tenant.
//
// It returns [ValidateServerAddress]'s error for a server address it refuses, allowing a plain
// http:// address when [InsecureServerAllowed], and
// ErrNewAgentWithConfigEmptyPrivateKey, ErrNewAgentWithConfigNilMode or
// ErrNewAgentWithConfigUnsupportedTransportVersion for the rest of the configuration.
//
// Check [Config] for more information.
func NewAgentWithConfig(config *Config, mode Mode) (*Agent, error) {
	if err := ValidateServerAddress(config.ServerAddress, InsecureServerAllowed()); err != nil {
		return nil, err
	}

	if config.PrivateKey == "" {
		return nil, ErrNewAgentWithConfigEmptyPrivateKey
	}

	if mode == nil {
		return nil, ErrNewAgentWithConfigNilMode
	}

	switch config.TransportVersion {
	case TransportV1, TransportV2:
	default:
		return nil, ErrNewAgentWithConfigUnsupportedTransportVersion
	}

	return &Agent{
		config: config,
		mode:   mode,
	}, nil
}

// Initialize initializes the ShellHub Agent, generating device identity, loading device information, generating or
// reading the device's private key, probing server information and authorizing device on ShellHub server.
//
// When Setup fails it returns Setup's error. Otherwise it returns [Agent.Authorize]'s:
// ErrAuthorizeNoNamespaceCredential, ErrDeviceRemoved wrapping the server's answer, or any other
// failure wrapped.
// ctx bounds the read of the device info, as in [Agent.Setup], and the authorization and its
// retries, as in [Agent.Authorize].
func (a *Agent) Initialize(ctx context.Context) error {
	if err := a.Setup(ctx); err != nil {
		return err
	}

	return a.Authorize(ctx)
}

// Setup prepares the agent for server communication without authorizing it:
// HTTP client, device identity, device info, key pair and server probe. None
// of these require a tenant, so a tenant-less agent can run Setup and pair.
// ctx bounds only the read of the device info.
//
// It returns the failure of the step that stopped it, wrapped: client.ErrParseAddress for a server
// address that does not parse; proxy.ErrUnsupportedScheme or proxy.ErrInvalidURL for a proxy it
// cannot use; sysinfo.ErrNoInterfaceFound when nothing identifies the device; [Mode.GetInfo]'s
// error; keygen.ErrPathTraversal for a key path that is not clean, or the error of creating or
// reading the key; and the client's error when the server probe fails.
func (a *Agent) Setup(ctx context.Context) error {
	var err error

	a.cli, err = client.NewClient(
		a.config.ServerAddress,
		client.WithVersion(a.config.Version),
		client.WithLogFields(a.CredentialFields),
	)
	if err != nil {
		return errors.Wrap(err, "failed to create the HTTP client")
	}

	log.WithFields(log.Fields{
		"server_address": a.config.ServerAddress,
		"proxy":          proxy.Redact(a.cli.Proxy()),
	}).Info("Connecting to the server")

	if err := a.generateDeviceIdentity(); err != nil {
		return errors.Wrap(err, "failed to generate device identity")
	}

	if err := a.loadDeviceInfo(ctx); err != nil {
		return errors.Wrap(err, "failed to load device info")
	}

	if err := a.ensurePrivateKey(); err != nil {
		return errors.Wrap(err, "failed to ensure private key")
	}

	if err := a.readKey(); err != nil {
		return errors.Wrap(err, "failed to read the device key")
	}

	if err := a.probeServerInfo(); err != nil {
		return errors.Wrap(err, "failed to probe server info")
	}

	return nil
}

// Authorize registers the device on the ShellHub server within its namespace.
// [Agent.Setup] must have been run first, and the device must carry something
// naming a namespace: a tenant (from configuration, or injected with
// [Agent.SetTenantID] after a pairing) or a provisioning key, which is
// namespace-scoped and so enrolls on its own. The tenant a provisioning key
// resolved to is adopted from the server's response. It returns
// ErrAuthorizeNoNamespaceCredential when the device carries neither,
// ErrDeviceRemoved wrapping the server's answer when the server answers 401,
// and any other failure wrapped, a 400 or 403 refusal included. ctx bounds the request and the
// retries of a refusal an operator can resolve; once it is done, the failure wraps ctx's error.
func (a *Agent) Authorize(ctx context.Context) error {
	if !a.config.HasNamespaceCredential() {
		return ErrAuthorizeNoNamespaceCredential
	}

	if err := a.authorize(ctx); err != nil {
		if errors.Is(err, ErrDeviceRemoved) {
			return err
		}

		if a.config.ProvisioningKey != "" && errors.Is(err, client.ErrBadRequest) {
			return errors.Wrap(err, "the server did not accept the device, most likely because of the provisioning key")
		}

		return errors.Wrap(err, "failed to authorize device with "+a.config.credential())
	}

	a.tenantMu.Lock()
	if a.config.TenantID == "" {
		a.config.TenantID = a.authData.TenantID
	}
	a.tenantMu.Unlock()

	a.closed.Store(false)

	a.logger = log.WithFields(log.Fields{
		"version":           a.config.Version,
		"tenant_id":         a.config.TenantID,
		"namespace":         a.authData.Namespace,
		"server_address":    a.config.ServerAddress,
		"ssh_endpoint":      a.serverInfo.Endpoints.SSH,
		"api_endpoint":      a.serverInfo.Endpoints.API,
		"transport_version": a.config.TransportVersion,
		"sshid":             fmt.Sprintf("%s.%s@%s", a.authData.Namespace, a.authData.Name, strings.Split(a.serverInfo.Endpoints.SSH, ":")[0]),
	})

	return nil
}

// CredentialFields returns [Config.CredentialFields] read under the lock that pairing and removal
// take to change the tenant, so it is safe to call from any goroutine.
func (a *Agent) CredentialFields() log.Fields {
	a.tenantMu.RLock()
	defer a.tenantMu.RUnlock()

	return a.config.CredentialFields()
}

// SetTenantID injects the tenant learned from a pairing so the agent can be authorized, and
// attributes it to that pairing so [Agent.Unpair] may forget it.
func (a *Agent) SetTenantID(tenant string) {
	a.tenantMu.Lock()
	defer a.tenantMu.Unlock()

	a.config.TenantID = tenant
	a.config.TenantOrigin = TenantFromPairing
}

// Unpair forgets the tenant a pairing gave the agent, deleting the file that persisted it, so the
// agent can pair again. It returns [ErrTenantFromEnvironment] and changes nothing when the tenant
// was configured instead, because the agent would only learn it again on its next start.
func (a *Agent) Unpair() error {
	a.tenantMu.Lock()
	defer a.tenantMu.Unlock()

	if a.config.TenantOrigin != TenantFromFile && a.config.TenantOrigin != TenantFromPairing {
		return ErrTenantFromEnvironment
	}

	if err := os.Remove(TenantFilePath(a.config.PrivateKey)); err != nil && !os.IsNotExist(err) {
		return err
	}

	a.config.TenantID = ""
	a.config.TenantOrigin = TenantFromNowhere

	return nil
}

func cleanKeyPath(raw string) (string, error) {
	cleaned := filepath.Clean(raw)
	if cleaned != raw {
		return "", keygen.ErrPathTraversal
	}

	return cleaned, nil
}

func (a *Agent) ensurePrivateKey() error {
	keyPath, err := cleanKeyPath(a.config.PrivateKey)
	if err != nil {
		return err
	}

	err = keygen.EnsurePrivateKey(keyPath)
	if errors.Is(err, keygen.ErrKeyPermissions) {
		log.WithError(err).WithField("path", keyPath).
			Warnf("the private key is not restricted to its owner; run: chmod 600 %s", keyPath)

		return nil
	}

	return err
}

func (a *Agent) readKey() error {
	keyPath, err := cleanKeyPath(a.config.PrivateKey)
	if err != nil {
		a.key = nil

		return err
	}

	key, err := keygen.ReadPrivateKey(keyPath)
	a.key = key

	return err
}

func (a *Agent) generateDeviceIdentity() error {
	if id := a.config.PreferredIdentity; id != "" {
		a.Identity = &models.DeviceIdentity{
			MAC: id,
		}

		return nil
	}

	iface, err := sysinfo.PrimaryInterface()
	if err != nil {
		return err
	}

	a.Identity = &models.DeviceIdentity{
		MAC: iface.HardwareAddr.String(),
	}

	return nil
}

func (a *Agent) loadDeviceInfo(ctx context.Context) error {
	info, err := a.mode.GetInfo(ctx)
	if err != nil {
		return err
	}

	a.Info = &models.DeviceInfo{
		ID:         info.ID,
		PrettyName: info.Name,
		Version:    a.config.Version,
		Platform:   a.config.Platform,
		Arch:       runtime.GOARCH,
	}

	return nil
}

func (a *Agent) currentDeviceInfo(ctx context.Context) *models.DeviceInfo {
	if a.Info == nil {
		return nil
	}

	info := *a.Info
	info.DockerEngine = a.config.Containers && server.ReachesDockerEngine(ctx)

	return &info
}

func (a *Agent) probeServerInfo() error {
	info, err := a.cli.GetInfo(a.config.Version)
	if err != nil {
		return err
	}

	a.serverInfo = info

	return nil
}

// ErrNoIdentityAndHostname is returned when the device can name itself neither by MAC nor by
// hostname, so the server would have nothing to identify it by.
var ErrNoIdentityAndHostname = errors.New("the device doesn't have a valid hostname and identity. Set PREFERRED_IDENTITY or PREFERRED_HOSTNAME to specify the device's name and identity")

func (a *Agent) buildDeviceAuth() (*models.DeviceAuth, error) {
	a.tenantMu.RLock()
	tenant := a.config.TenantID
	a.tenantMu.RUnlock()

	auth := &models.DeviceAuth{
		Hostname:        a.config.PreferredHostname,
		Identity:        a.Identity,
		TenantID:        tenant,
		PublicKey:       string(keygen.EncodePublicKeyToPem(&a.key.PublicKey)),
		ProvisioningKey: a.config.ProvisioningKey,
	}

	if auth.Hostname == "" && (auth.Identity == nil || auth.Identity.MAC == "") {
		return nil, ErrNoIdentityAndHostname
	}

	return auth, nil
}

func (a *Agent) authorize(ctx context.Context) error {
	auth, err := a.buildDeviceAuth()
	if err != nil {
		return err
	}

	req := &models.DeviceAuthRequest{
		Info:       a.currentDeviceInfo(ctx),
		DeviceAuth: auth,
	}

	a.authMu.Lock()
	defer a.authMu.Unlock()

	data, err := a.cli.AuthDevice(ctx, req, a.key)
	if errors.Is(err, client.ErrUnauthorized) {
		return fmt.Errorf("%w: %w", ErrDeviceRemoved, err)
	}

	if err != nil {
		return err
	}

	a.authData = data

	return nil
}

func (a *Agent) auth() *models.DeviceAuthResponse {
	a.authMu.Lock()
	defer a.authMu.Unlock()

	return a.authData
}

// CreatePairing submits this tenant-less agent's identity to the server and
// returns a short-lived pairing code. [Agent.Setup] must have been run first.
// It signs the request with the device key, which is how the server tells
// this agent from anyone else who sends the same public key, and names the
// code kept at [PairingCodeFilePath] from an earlier call, so the server can
// give that code back, or the tenant it was accepted into, instead of a new
// one. It keeps the code it gets there and removes the file once the answer
// carries no code. A file it cannot read costs this call its resume, one it
// cannot write costs the next call's, and one it cannot remove costs nothing
// beyond a new code; each is logged.
// It blocks until the server accepts the request, refuses it, or ctx ends. It
// returns [ErrNoIdentityAndHostname] when the agent has neither, ctx's error
// when ctx ends first, the error [client.ErrorFromResponse] maps a refusal to,
// client.ErrEmptyResponse for an acceptance without a body, and any other
// failure of the request as resty reports it, such as a body that does not
// decode.
func (a *Agent) CreatePairing(ctx context.Context) (*models.DevicePairing, error) {
	auth, err := a.buildDeviceAuth()
	if err != nil {
		return nil, err
	}

	codeFile := PairingCodeFilePath(a.config.PrivateKey)

	held, err := readLineFile(codeFile)
	if err != nil {
		log.WithError(err).WithField("file", codeFile).Warn("Failed to read the pairing code this device was given; asking for a new one")
	}

	pairing, err := a.cli.CreateDevicePairing(ctx, &models.DevicePairingRequest{
		Hostname:  auth.Hostname,
		Identity:  auth.Identity,
		Info:      a.Info,
		PublicKey: auth.PublicKey,
		Code:      held,
	}, a.key)
	if err != nil {
		return nil, err
	}

	keepPairingCode(codeFile, held, pairing.Code)

	return pairing, nil
}

func keepPairingCode(path, held, given string) {
	switch given {
	case held:
		return
	case "":
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.WithError(err).WithField("file", path).Warn("Failed to remove the pairing code of an accepted device")
		}
	default:
		if err := writeLineFile(path, given); err != nil {
			log.WithError(err).WithField("file", path).Warn("Failed to keep the pairing code; a restart asks for a new one")
		}
	}
}

// GetPairingStatus polls the outcome of a pairing code. It blocks until the
// server answers, refuses, or ctx ends. It returns ctx's error when ctx ends
// first, the error [client.ErrorFromResponse] maps a refusal to, such as
// client.ErrNotFound for an unknown code, client.ErrEmptyResponse for an
// answer without a body, and any other failure of the request as resty
// reports it, such as a body that does not decode.
func (a *Agent) GetPairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error) {
	return a.cli.GetDevicePairingStatus(ctx, code)
}

// CreateDeviceLoginCode requests a short-lived code that deep-links this device into the
// console's accept page. The agent must be initialized first.
func (a *Agent) CreateDeviceLoginCode() (*models.DeviceLoginCode, error) {
	return a.cli.CreateDeviceLoginCode(a.authData.Token)
}

// DeviceStatus returns the device's current status on the server. The agent must be
// initialized first.
func (a *Agent) DeviceStatus() (models.DeviceStatus, error) {
	res, err := a.cli.GetDeviceAuthStatus(a.authData.Token)
	if err != nil {
		return models.DeviceStatusEmpty, err
	}

	return res.Status, nil
}

// Namespace returns the name of the namespace the device belongs to. The agent must be
// initialized first.
func (a *Agent) Namespace() string {
	return a.authData.Namespace
}

// EnrollmentStatus returns the device's status as the server reported it on the last
// authorization, such as accepted, pending or rejected. It is empty when the server did not
// report one: an older server, or a current one answering from its authorization cache. Unlike
// [Agent.DeviceStatus] it makes no request. The agent must be authorized first.
func (a *Agent) EnrollmentStatus() models.DeviceStatus {
	return a.authData.Status
}

func (a *Agent) isClosed() bool {
	return a.closed.Load()
}

// Close closes the ShellHub Agent's listening, stoping it from receive new connection requests.
func (a *Agent) Close() error {
	a.closed.Store(true)

	l := a.listener.Load()
	if l == nil {
		return nil
	}

	return (*l).Close()
}

// The transport protocols an agent can speak to the server. V1 tunnels HTTP over the
// connection; V2 multiplexes streams by protocol name.
const (
	TransportV1 = 1
	TransportV2 = 2
)

// Listen serves connections until ctx is cancelled, using the transport named by the
// configuration. It requires a prior Authorize, whose logger it reports through. It authorizes
// again before every tunnel it opens, and returns [ErrDeviceRemoved] once the server refuses the
// device, from that or from the periodic ping.
func (a *Agent) Listen(ctx context.Context) error {
	a.mode.Serve(a)

	switch a.config.TransportVersion {
	case TransportV1:
		tun := tunnel.NewTunnelV1()

		tun.Handle(HandleSSHOpenV1, sshHandlerV1(a))
		tun.Handle(HandleSSHCloseV1, sshCloseHandlerV1(a))
		tun.Handle(HandleHTTPProxyV1, httpProxyHandlerV1(a))

		return a.serveTunnel(ctx, func(ctx context.Context) (net.Listener, error) {
			return a.cli.NewReverseListenerV1(ctx, a.auth().Token, tunnelproto.ConnectionV1Path)
		}, tun.Listen)
	case TransportV2:
		tun := tunnel.NewTunnelV2()

		tun.Handle(tunnelproto.ProtoSSHOpen, sshHandlerV2(a))
		tun.Handle(tunnelproto.ProtoSSHClose, sshCloseHandlerV2(a))
		tun.Handle(tunnelproto.ProtoHTTPProxy, httpProxyHandlerV2())

		return a.serveTunnel(ctx, func(ctx context.Context) (net.Listener, error) {
			auth := a.auth()

			return a.cli.NewReverseListenerV2(ctx, auth.Token, tunnelproto.ConnectionV2Path, client.NewReverseV2ConfigFromMap(auth.Config))
		}, tun.Listen)
	default:
		return fmt.Errorf("unsupported transport version: %d", a.config.TransportVersion)
	}
}

func (a *Agent) serveTunnel(parent context.Context, dial func(context.Context) (net.Listener, error), serve func(context.Context, net.Listener) error) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	a.listening = make(chan bool)

	go a.ping(ctx, cancel)

	if a.config.Containers {
		go containers.NewReporter(server.DialDockerEngine, func(ctx context.Context, report *requests.ContainerReport) error {
			err := a.cli.ReportContainers(ctx, report, a.auth().Token)

			for _, refusal := range []error{client.ErrNotFound, client.ErrMethodNotAllowed, client.ErrForbidden} {
				if errors.Is(err, refusal) {
					return containers.ErrUnsupported
				}
			}

			return err
		}).Run(ctx)
	}

	logger := a.logger.WithField("transport", "tunnel")

	go func() {
		tunnelServer := connectivity.NewTracker(logger)
		backoff := newReconnectBackoff()

		for {
			if a.isClosed() || ctx.Err() != nil {
				logger.Info("Stopped listening for connections")

				cancel(nil)

				return
			}

			if err := a.authorize(ctx); err != nil {
				if errors.Is(err, ErrDeviceRemoved) {
					cancel(err)

					return
				}

				tunnelServer.Lost(err)
				waitToReconnect(ctx, backoff.next())

				continue
			}

			listener, err := dial(ctx)
			if err != nil {
				tunnelServer.Lost(err)
				waitToReconnect(ctx, backoff.next())

				continue
			}
			a.listener.Store(&listener)

			if !tunnelServer.Recovered() {
				logger.Info("Server connection established")
			}

			a.signalListening(ctx, true)

			stable := time.After(reconnectStableAfter)

			if err := serve(ctx, listener); err != nil {
				logger.WithError(err).Error("Tunnel listener exited with error")
			}

			a.signalListening(ctx, false)

			select {
			case <-stable:
				backoff.reset()
			default:
			}

			waitToReconnect(ctx, backoff.next())
		}
	}()

	<-ctx.Done()

	closeErr := a.Close()
	if cause := context.Cause(ctx); errors.Is(cause, ErrDeviceRemoved) {
		return cause
	}

	return closeErr
}

func (a *Agent) signalListening(ctx context.Context, listening bool) {
	select {
	case a.listening <- listening:
	case <-ctx.Done():
	}
}

func waitToReconnect(ctx context.Context, delay time.Duration) {
	select {
	case <-time.After(delay):
	case <-ctx.Done():
	}
}

// AgentPingDefaultInterval is the default time interval between ping on agent.
const AgentPingDefaultInterval = 10 * time.Minute

const (
	reconnectBackoffBase = 10 * time.Second
	reconnectBackoffMax  = 2 * time.Minute
	reconnectStableAfter = 2 * time.Minute
)

type reconnectBackoff struct {
	window time.Duration
	random func(n int64) int64
}

func newReconnectBackoff() *reconnectBackoff {
	return &reconnectBackoff{
		window: reconnectBackoffBase,
		random: func(n int64) int64 {
			offset, _ := rand.Int(rand.Reader, big.NewInt(n))

			return offset.Int64()
		},
	}
}

func (b *reconnectBackoff) next() time.Duration {
	delay := time.Duration(b.random(int64(b.window)))

	b.window = min(2*b.window, reconnectBackoffMax)

	return delay
}

func (b *reconnectBackoff) reset() {
	b.window = reconnectBackoffBase
}

func nextPingInterval(base time.Duration) time.Duration {
	spread := base / 5

	offset, _ := rand.Int(rand.Reader, big.NewInt(int64(2*spread)+1))

	return base - spread + time.Duration(offset.Int64())
}

func (a *Agent) ping(ctx context.Context, removed context.CancelCauseFunc) {
	select {
	case <-a.listening:
	case <-ctx.Done():
		return
	}

	ticker := time.NewTicker(nextPingInterval(AgentPingDefaultInterval))
	defer ticker.Stop()

	authorization := connectivity.NewTracker(a.logger.WithField("transport", "ping"))

	for {
		if a.isClosed() {
			return
		}

		select {
		case <-ctx.Done():
			log.WithFields(log.Fields{
				"version":        a.config.Version,
				"tenant_id":      a.auth().Namespace,
				"server_address": a.config.ServerAddress,
			}).Debug("stopped pinging server due to context cancellation")

			return
		case ok := <-a.listening:
			if ok {
				log.WithFields(log.Fields{
					"version":        a.config.Version,
					"tenant_id":      a.auth().Namespace,
					"server_address": a.config.ServerAddress,
					"timestamp":      time.Now(), //nolint:forbidigo // a log line's timestamp is wall-clock time
				}).Debug("Starting the ping interval to server")

				ticker.Reset(nextPingInterval(AgentPingDefaultInterval))
			} else {
				log.WithFields(log.Fields{
					"version":        a.config.Version,
					"tenant_id":      a.auth().Namespace,
					"server_address": a.config.ServerAddress,
					"timestamp":      time.Now(), //nolint:forbidigo // a log line's timestamp is wall-clock time
				}).Debug("Stopped pinging server due listener status")

				ticker.Stop()
			}
		case <-ticker.C:
			if err := a.authorize(ctx); err != nil {
				if errors.Is(err, ErrDeviceRemoved) {
					removed(err)

					return
				}

				authorization.Refused(err)
			} else {
				authorization.Recovered()
			}

			log.WithFields(log.Fields{
				"version":        a.config.Version,
				"tenant_id":      a.auth().Namespace,
				"server_address": a.config.ServerAddress,
				"name":           a.auth().Name,
				"hostname":       a.config.PreferredHostname,
				"identity":       a.config.PreferredIdentity,
				"timestamp":      time.Now(), //nolint:forbidigo // a log line's timestamp is wall-clock time
			}).Info("Ping")

			ticker.Reset(nextPingInterval(AgentPingDefaultInterval))
		}
	}
}

// CheckUpdate gets the ShellHub's server version.
func (a *Agent) CheckUpdate() (*semver.Version, error) {
	info, err := a.cli.GetInfo(a.config.Version)
	if err != nil {
		return nil, err
	}

	return semver.NewVersion(info.Version)
}

// GetInfo gets the ShellHub's server information like version and endpoints, and updates the Agent's server's info.
func (a *Agent) GetInfo() (*models.Info, error) {
	if a.serverInfo != nil {
		return a.serverInfo, nil
	}

	info, err := a.cli.GetInfo(a.config.Version)
	if err != nil {
		return nil, err
	}

	a.serverInfo = info

	return info, nil
}

// GetInfo gets information like the version and the enpoints for HTTP and SSH to ShellHub server.
func GetInfo(cfg *Config) (*models.Info, error) {
	cli, err := client.NewClient(cfg.ServerAddress)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create the HTTP client")
	}

	info, err := cli.GetInfo(cfg.Version)
	if err != nil {
		return nil, err
	}

	return info, nil
}
