package environment

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	rediscache "github.com/go-redis/cache/v9"
	"github.com/go-resty/resty/v2"
	"github.com/joho/godotenv"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/testport"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	tc "github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/modules/compose"
)

// Config describes a ShellHub stack to bring up. Zero values select sensible defaults:
// community edition, random ports, random network, cloudDir at ../../cloud. Run is required:
// the stack's images, containers and network belong to it.
//
// License, Unlicensed and Located apply to the enterprise and cloud editions. License is the
// license the server loads from its license file on startup, [FullLicense] when nil, and needs a run
// that issues licenses, see [StartRun]. Unlicensed starts the server with no license file at all.
// Located gives the server a GeoIP database that places every address at that location.
//
// SuppliedCertificate and ACME turn the gateway's automatic HTTPS on and publish its HTTPS port on
// HTTPSPort, random when empty. SuppliedCertificate is the certificate the gateway serves instead of
// obtaining one. ACME starts a Pebble ACME server in the stack and points the gateway's ACME CA at
// it. Pebble validates every challenge without reaching the gateway, so SHELLHUB_DOMAIN only has to
// be a name the gateway asks a public CA for, which localhost is not. AutoSSL turns the gateway's
// automatic HTTPS on with neither, so the gateway gets its certificates on its own; the gateway then
// redirects a plain HTTP request to the instance's domain to HTTPS on port 443, which the stack
// does not publish.
//
// ACMEDNS, which needs ACME, sets SHELLHUB_WEB_ENDPOINTS_DOMAIN to [ACMEDNSWebEndpointsDomain] and
// has the gateway prove that domain's wildcard over DNS-01 with its acme-dns provider. Up registers
// an account on an acme-dns server first, through the server's own API, and hands its credentials
// to the gateway. The acme-dns server then runs in the server's network namespace as its DNS,
// answering for the parent of the web endpoint domain, with the challenge name a CNAME to the
// account's record, as an operator delegates it.
//
// StripeEvents applies to the cloud edition. It runs stripe-cli, which forwards every event on the
// Stripe test account to the stack's webhook, asynchronously and in no fixed order. Without it the
// stack receives none of Stripe's own events.
//
// TelemetryCollectorImage, when set, runs that image as the stack's telemetry collector and points
// the server at it with telemetry on. The collector listens on TelemetryCollectorPort and is healthy
// before the server starts, so it receives the instance started event too. A test's own
// SHELLHUB_TELEMETRY in Envs still wins.
//
// MCPOAuthClientMetadata applies to the enterprise and cloud editions. It runs a server on the
// stack's network that serves an AI client's metadata document over HTTPS at
// [MCPMetadataClientID], with a certificate the server trusts, and lets the server fetch it from
// that private address.
//
// FailureLog, when set, is the file Up writes the logs of every container the stack started to when
// the stack fails to come up, before it takes the stack down. The first write a run makes to a path
// replaces the file, and its later writes to that path append.
type Config struct {
	Edition                 Edition
	Name                    string
	HTTPPort                string
	HTTPSPort               string
	SSHPort                 string
	Network                 string
	CloudDir                string
	Envs                    map[string]string
	Run                     *Run
	License                 *License
	Unlicensed              bool
	Located                 *Location
	SuppliedCertificate     *Certificate
	ACME                    bool
	ACMEDNS                 bool
	AutoSSL                 bool
	StripeEvents            bool
	TelemetryCollectorImage string
	MCPOAuthClientMetadata  bool
	FailureLog              string
}

// TelemetryCollectorPort is the port the collector of a stack started with
// [Config.TelemetryCollectorImage] listens on.
const TelemetryCollectorPort = "9877"

const (
	defaultCloudDir           = "../../cloud"
	buildComposeFile          = "../docker-compose.test.build.yml"
	layerCacheComposeFile     = "../docker-compose.test.cache.yml"
	layerCachePushComposeFile = "../docker-compose.test.cache-push.yml"
	layerCacheEnv             = "SHELLHUB_E2E_LAYER_CACHE"
)

type imageBuild struct {
	run     string
	edition Edition
}

var stackImages struct {
	sync.Mutex
	built map[imageBuild]bool
}

// Stack is a running ShellHub compose stack. All methods return errors instead of calling
// [testing.T], so standalone binaries can use it. The test-time wrapper is [DockerCompose].
type Stack struct {
	name      string
	files     []string
	envs      map[string]string
	services  map[Service]*tc.DockerContainer
	client    *resty.Client
	anonymous *resty.Client
	dc        compose.ComposeStack
	run       *Run
	network   string
	artifacts []string
}

var errNoRun = errors.New("the stack config has no run to own its images")

func (cfg Config) validate() error {
	switch {
	case cfg.Run == nil:
		return errNoRun
	case cfg.StripeEvents && !cfg.Edition.profile().cloud:
		return errStripeEventsOutsideCloud
	case cfg.ACMEDNS && !cfg.ACME:
		return errACMEDNSWithoutACME
	case cfg.SuppliedCertificate != nil && cfg.ACME:
		return errSuppliedCertificateAndACME
	case cfg.Unlicensed && cfg.License != nil:
		return errLicensedAndUnlicensed
	}

	return nil
}

// Up brings a ShellHub stack up according to cfg, blocking until every service is running and
// healthy. The first Up per edition in a run builds the images, tagged with the run's ID, unless
// [BuildStackImages] or [BuildEditionImages] built them; later Ups reuse them. The stack's network is created by the run,
// so Up returns an error when cfg has no run and when the daemon refuses the network. It also returns an error, after taking the
// stack down, when compose fails, when the daemon cannot list the stack's containers, or when a
// service comes up without the run's labels. A cloud stack bills through Stripe test mode: Up
// returns an error naming the first of STRIPE_SECRET_KEY, STRIPE_PRICE_ID and
// SHELLHUB_STRIPE_PUBLISHABLE_KEY missing from both the shell and .env.override, and an error when
// Stripe returns no webhook secret for the key. Stripe's own events reach a cloud stack only with
// StripeEvents set, and Up returns an error when a stack of another edition sets it; without it a
// test delivers the events it needs, see [DockerCompose.StripeSignature]. A cloud stack delivers its
// email over SMTP to a Mailpit whose HTTP API it publishes on a random host port, see
// [Stack.MailpitURL]. An enterprise or cloud stack with Unlicensed set loads no license file;
// otherwise it loads the one cfg names, signed by its run's issuer. Up returns an error when an enterprise or cloud stack finds no cloud source (a
// go.mod) in CloudDir, when a cloud stack finds no docker-compose.yml there, when an enterprise or
// cloud stack without Unlicensed has a run that issues no licenses, when cfg asks for a license
// and for none, when the run's issuer cannot encode its public key or sign the license, when a
// license or GeoIP path cannot be resolved or its file written, and when a community stack asks
// for a license, for no license, or for a GeoIP database. It returns an error when cfg asks for
// both a supplied certificate and ACME, when it asks for ACMEDNS without ACME, when a certificate
// cannot be generated, when a certificate, Pebble or acme-dns configuration path cannot be resolved
// or its file written, and when acme-dns cannot be started or does not register an account. A stack that
// fails to come up leaves no license, GeoIP, certificate, Pebble or acme-dns file behind. Once the stack's
// containers exist, a failure also writes their logs to cfg.FailureLog when that is set, and names
// the file in the error returned when it wrote at least one container's logs; an error writing
// them is joined to it.
func Up(ctx context.Context, cfg Config) (_ *Stack, err error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	if cfg.CloudDir == "" {
		cfg.CloudDir = defaultCloudDir
	}

	build, err := newStackBuild(cfg.Edition, cfg.CloudDir, cfg.Run)
	if err != nil {
		return nil, err
	}

	files := build.composeFiles

	var billingEnvs map[string]string
	if cfg.Edition.profile().cloud {
		if billingEnvs, err = stripeEnvs(ctx, cfg.CloudDir); err != nil {
			return nil, err
		}
	}

	var stripeEventsEnvs map[string]string
	if cfg.StripeEvents {
		stripeEventsEnvs = map[string]string{"COMPOSE_PROFILES": "stripe"}
	}

	ports := []*string{&cfg.HTTPPort, &cfg.SSHPort}
	if cfg.SuppliedCertificate != nil || cfg.ACME || cfg.AutoSSL {
		ports = append(ports, &cfg.HTTPSPort)
	}

	var mailpitPort string
	if cfg.Edition.profile().cloud {
		ports = append(ports, &mailpitPort)
	}

	for _, port := range ports {
		if *port != "" {
			continue
		}

		r, err := testport.Reserve()
		if err != nil {
			return nil, err
		}

		defer r.Release() //nolint:errcheck // the stack holds the port once compose binds it; a failed close changes nothing

		*port = r.Port()
	}

	if cfg.Network == "" {
		cfg.Network = "shellhub_network_" + uuid.Generate()
	}

	if cfg.Name == "" {
		cfg.Name = uuid.Generate()
	}

	var (
		licenseVars map[string]string
		geoIPVars   map[string]string
		artifacts   []string
	)

	defer func() {
		if err != nil {
			err = errors.Join(err, removeArtifacts(artifacts))
		}
	}()

	if cfg.Edition.profile().paid {
		if licenseVars, artifacts, err = cfg.licensingEnvs(); err != nil {
			return nil, err
		}

		if cfg.Located != nil {
			var dir string

			geoIPVars, dir, err = cfg.geoIPEnvs()
			artifacts = append(artifacts, dir)

			if err != nil {
				return nil, err
			}

			files = append(files, "../docker-compose.geoip.test.yml")
		}
	} else if cfg.License != nil || cfg.Unlicensed || cfg.Located != nil {
		return nil, errors.New("the community edition loads no license and locates no address")
	}

	https, err := cfg.httpsLayer(ctx)
	artifacts = append(artifacts, https.artifacts...)

	if err != nil {
		return nil, err
	}

	files = append(files, https.composeFiles...)

	var telemetryVars map[string]string
	if cfg.TelemetryCollectorImage != "" {
		files = append(files, "../docker-compose.telemetry.test.yml")
		telemetryVars = map[string]string{
			"SHELLHUB_TELEMETRY":                      "true",
			"SHELLHUB_TELEMETRY_ENDPOINT":             "http://" + string(ServiceTelemetryCollector) + ":" + TelemetryCollectorPort,
			"SHELLHUB_TEST_TELEMETRY_COLLECTOR_IMAGE": cfg.TelemetryCollectorImage,
			"SHELLHUB_TEST_TELEMETRY_COLLECTOR_PORT":  TelemetryCollectorPort,
		}
	}

	var mcpMetadataVars map[string]string
	if cfg.MCPOAuthClientMetadata {
		var dir string

		mcpMetadataVars, dir, err = cfg.mcpMetadataLayer()
		artifacts = append(artifacts, dir)

		if err != nil {
			return nil, err
		}

		files = append(files, "../docker-compose.mcpoauth.test.yml")
	}

	merged, err := mergeEnvs(build.envFiles, build.envs, licenseVars, geoIPVars, https.envs, billingEnvs, stripeEventsEnvs, telemetryVars, mcpMetadataVars, map[string]string{
		"SHELLHUB_HTTP_PORT":         cfg.HTTPPort,
		"SHELLHUB_SSH_PORT":          cfg.SSHPort,
		"SHELLHUB_TEST_MAILPIT_PORT": mailpitPort,
	}, publicURLEnvs(https.envs, cfg.HTTPPort), cfg.Envs, map[string]string{
		"SHELLHUB_NETWORK":          cfg.Network,
		"SHELLHUB_NETWORK_EXTERNAL": "true",
	}, cfg.Run.composeEnvs())
	if err != nil {
		return nil, err
	}

	built := imageBuild{run: cfg.Run.ID(), edition: cfg.Edition}

	stackImages.Lock()
	if stackImages.built == nil {
		stackImages.built = make(map[imageBuild]bool)
	}

	needsBuild := !stackImages.built[built]
	if needsBuild {
		defer stackImages.Unlock()

		files = append(files, buildComposeFiles()...)
	} else {
		stackImages.Unlock()
	}

	tcDc, err := newComposeStack(cfg.Name, files)
	if err != nil {
		return nil, err
	}

	if err := cfg.Run.createNetwork(ctx, cfg.Network); err != nil {
		return nil, fmt.Errorf("creating network %s: %w", cfg.Network, err)
	}

	stack := &Stack{
		name:      cfg.Name,
		files:     files,
		envs:      merged,
		services:  make(map[Service]*tc.DockerContainer),
		client:    newClient(cfg.HTTPPort),
		anonymous: newClient(cfg.HTTPPort),
		dc:        tcDc,
		run:       cfg.Run,
		network:   cfg.Network,
		artifacts: artifacts,
	}

	down := func(err error) error {
		if cfg.FailureLog != "" {
			kept, logErr := cfg.Run.keepProjectLogs(context.WithoutCancel(ctx), cfg.Name, cfg.FailureLog)
			if kept > 0 {
				err = fmt.Errorf("%w; the logs of the stack's containers are in %s", err, cfg.FailureLog)
			}

			err = errors.Join(err, logErr)
		}

		return errors.Join(err, stack.Down(context.WithoutCancel(ctx)))
	}

	if err := tcDc.WithEnv(merged).Up(ctx, compose.Wait(true)); err != nil {
		return nil, down(errors.Join(err, cfg.Run.unhealthyServices(context.WithoutCancel(ctx), cfg.Name)))
	}

	if needsBuild {
		stackImages.built[built] = true
	}

	if err := cfg.Run.requireLabels(ctx, cfg.Name); err != nil {
		return nil, down(err)
	}

	services := []Service{ServiceRelay, ServiceServer, ServicePostgres, ServiceRedis}
	if cfg.Edition.profile().paid {
		services = append(services, ServiceObjectStorage)
	}

	if cfg.TelemetryCollectorImage != "" {
		services = append(services, ServiceTelemetryCollector)
	}

	for _, svc := range services {
		c, err := tcDc.ServiceContainer(ctx, string(svc))
		if err != nil {
			return nil, down(err)
		}

		stack.services[svc] = c
	}

	return stack, nil
}

type stackBuild struct {
	composeFiles []string
	envFiles     []string
	envs         map[string]string
}

func buildComposeFiles() []string {
	files := []string{buildComposeFile}

	cache := imageCacheFromEnv()
	if cache.repository == "" {
		return files
	}

	files = append(files, layerCacheComposeFile)
	if cache.push {
		files = append(files, layerCachePushComposeFile)
	}

	return files
}

func newStackBuild(edition Edition, cloudDir string, run *Run) (stackBuild, error) {
	files, err := edition.composeFiles(cloudDir)
	if err != nil {
		return stackBuild{}, err
	}

	envs, err := edition.envs(cloudDir)
	if err != nil {
		return stackBuild{}, err
	}

	if issuer := run.LicenseIssuer(); edition.profile().paid && issuer != nil {
		flags, err := issuer.ldflags()
		if err != nil {
			return stackBuild{}, err
		}

		envs[goLDFlagsEnv] = flags
	}

	if cache := imageCacheFromEnv(); cache.repository != "" {
		envs[layerCacheEnv] = cache.repository
	}

	return stackBuild{composeFiles: files, envFiles: edition.envFiles(cloudDir), envs: envs}, nil
}

func newComposeStack(name string, files []string) (*compose.DockerCompose, error) {
	if err := pinDockerHost(); err != nil {
		return nil, err
	}

	return compose.NewDockerComposeWith(
		compose.StackIdentifier(name),
		compose.WithStackFiles(files...),
		compose.WithLogger(log.New(io.Discard, "", log.LstdFlags)),
	)
}

func newClient(port string) *resty.Client {
	return resty.New().SetBaseURL("http://localhost:" + port).SetContentLength(true)
}

func publicURLEnvs(httpsEnvs map[string]string, httpPort string) map[string]string {
	if httpsEnvs["SHELLHUB_AUTO_SSL"] == "true" || httpPort == "" {
		return nil
	}

	return map[string]string{"SHELLHUB_PUBLIC_URL": "http://localhost:" + httpPort}
}

func mergeEnvs(files []string, layers ...map[string]string) (map[string]string, error) {
	merged := make(map[string]string)
	for _, f := range files {
		fileEnvs, err := godotenv.Read(f)
		if err != nil {
			return nil, fmt.Errorf("reading env file %s: %w", f, err)
		}

		maps.Copy(merged, fileEnvs)
	}

	for _, layer := range layers {
		maps.Copy(merged, layer)
	}

	return merged, nil
}

// Attach reconnects to an existing compose project by name without starting it. It is used
// to tear down a stack from a different process than the one that brought it up, so the stack it
// returns owns the license, GeoIP, certificate, Pebble and acme-dns files [Up] writes for a stack of that name. It returns an
// error when the compose project cannot be loaded or those files' paths cannot be resolved.
func Attach(ctx context.Context, name string, files []string, envs map[string]string) (*Stack, error) {
	tcDc, err := newComposeStack(name, files)
	if err != nil {
		return nil, err
	}

	artifacts, err := stackArtifacts(name)
	if err != nil {
		return nil, err
	}

	s := &Stack{
		files:     files,
		envs:      envs,
		services:  make(map[Service]*tc.DockerContainer),
		dc:        tcDc,
		artifacts: artifacts,
	}

	if envs != nil {
		if port := envs["SHELLHUB_HTTP_PORT"]; port != "" {
			s.client = newClient(port)
			s.anonymous = newClient(port)
		}
	}

	for _, svc := range knownServices {
		c, err := tcDc.ServiceContainer(ctx, string(svc))
		if err == nil {
			s.services[svc] = c
		}
	}

	return s, nil
}

// Down removes the stack's containers and volumes, and keeps its images. Once compose is down, it
// also removes the stack's license, GeoIP, certificate, Pebble and acme-dns files, and the network of a stack [Up] started; a
// stack from [Attach] leaves its network to [Run.Close]. It returns the compose error alone,
// stopping there, or the errors from removing the network and the files, joined. ctx bounds
// compose and the network.
func (s *Stack) Down(ctx context.Context) error {
	err := s.dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true))
	if err != nil {
		return err
	}

	if s.run == nil {
		return removeArtifacts(s.artifacts)
	}

	return errors.Join(s.run.removeNetwork(ctx, s.network), removeArtifacts(s.artifacts))
}

// Files returns a copy of the compose file list used to start the stack.
func (s *Stack) Files() []string { return slices.Clone(s.files) }

// Envs returns a copy of the environment the stack was started with.
func (s *Stack) Envs() map[string]string { return maps.Clone(s.envs) }

// BaseURL returns the HTTP base URL for the running stack.
func (s *Stack) BaseURL() string { return "http://localhost:" + s.envs["SHELLHUB_HTTP_PORT"] }

// HTTPSAddress returns the host:port the gateway publishes HTTPS on. Only a stack started with
// [Config.SuppliedCertificate], [Config.ACME] or [Config.AutoSSL] publishes it.
func (s *Stack) HTTPSAddress() string { return "localhost:" + s.envs["SHELLHUB_HTTPS_PORT"] }

// MailpitURL returns the base URL of the HTTP API of the Mailpit that catches the stack's email.
// Only a cloud stack runs one; for any other it returns "".
func (s *Stack) MailpitURL() string {
	if port := s.envs["SHELLHUB_TEST_MAILPIT_PORT"]; port != "" {
		return "http://localhost:" + port
	}

	return ""
}

// SSHAddress returns the host:port the gateway's SSH listener is reachable at.
func (s *Stack) SSHAddress() string { return "localhost:" + s.envs["SHELLHUB_SSH_PORT"] }

// Service returns the container handle for the named compose service, or nil when the
// service was not found (which is normal after [Attach] if the stack is not running).
func (s *Stack) Service(svc Service) *tc.DockerContainer { return s.services[svc] }

// R returns a [resty.Request] pointed at the stack's HTTP base URL.
func (s *Stack) R(ctx context.Context) *resty.Request { return s.client.R().SetContext(ctx) }

// Anonymous returns a request carrying no credential, whatever token [Stack.JWT] has installed on
// the shared client. It comes from a client of its own because resty falls back to the client's
// token whenever a request sets none, so no per-request call can take a credential away. Call
// SetAuthToken on the returned request to authenticate as someone other than the bearer [Stack.R]
// carries.
func (s *Stack) Anonymous(ctx context.Context) *resty.Request {
	return s.anonymous.R().SetContext(ctx)
}

// JWT makes every subsequent request from [Stack.R] authenticate as the bearer of token.
func (s *Stack) JWT(token string) {
	s.client.SetAuthScheme("Bearer")
	s.client.SetAuthToken(token)
}

// ServerMetric returns the value of the unlabelled Prometheus series name that the server publishes
// on its operator listener, read with curl from inside the server container, since that listener
// binds loopback alone. ctx bounds the exec. It returns an error when the exec cannot run,
// its output cannot be read, curl exits non-zero, or the series is missing or not a number.
func (s *Stack) ServerMetric(ctx context.Context, name string) (float64, error) {
	code, output, err := s.Service(ServiceServer).Exec(ctx, []string{"curl", "-sf", "http://localhost:9091/metrics"}, tcexec.Multiplexed())
	if err != nil {
		return 0, err
	}

	body, err := io.ReadAll(output)
	if err != nil {
		return 0, err
	}

	if code != 0 {
		return 0, fmt.Errorf("reading the server's metrics exited with %d: %s", code, body)
	}

	for line := range strings.SplitSeq(string(body), "\n") {
		value, found := strings.CutPrefix(line, name+" ")
		if !found {
			continue
		}

		return strconv.ParseFloat(strings.TrimSpace(value), 64)
	}

	return 0, fmt.Errorf("the server publishes no series %s", name)
}

// Admin runs `/server admin <args>` inside the server container.
func (s *Stack) Admin(ctx context.Context, args ...string) error {
	code, output, err := s.Service(ServiceServer).Exec(ctx, append([]string{"/server", "admin"}, args...), tcexec.Multiplexed())
	if err != nil {
		return err
	}

	if code != 0 {
		body, _ := io.ReadAll(output)

		return fmt.Errorf("admin %v exited with %d: %s", args, code, body)
	}

	return nil
}

// SQL runs statement through psql in the postgres container, against the database the server
// uses, and returns what psql printed. Each entry of vars becomes a psql variable the statement
// reads as :'name', so a value never needs quoting into the statement. ctx bounds the exec. It
// returns the error of an exec that could not start or whose output could not be read, and an
// error carrying psql's output when psql exits non-zero, which it does for a statement that
// fails.
func (s *Stack) SQL(ctx context.Context, statement string, vars map[string]string) (string, error) {
	return s.psql(ctx, statement, vars)
}

// SQLValue runs query like [Stack.SQL] and returns the one value it selects, as psql prints it
// unaligned: "t" or "f" for a boolean, an empty string for NULL. It returns the errors [Stack.SQL]
// does, an error when the query selects no row, and an error when psql prints more than one line,
// which it does for more than one row and for a value holding a line break.
func (s *Stack) SQLValue(ctx context.Context, query string, vars map[string]string) (string, error) {
	output, err := s.psql(ctx, query, vars, "--tuples-only", "--no-align")
	if err != nil {
		return "", err
	}

	if output == "" {
		return "", errors.New("the query selected no row")
	}

	value, rest, _ := strings.Cut(strings.TrimSuffix(output, "\n"), "\n")
	if rest != "" {
		return "", fmt.Errorf("psql printed more than one line: %q", output)
	}

	return value, nil
}

func (s *Stack) sqlInt(ctx context.Context, query string, vars map[string]string) (int, error) {
	value, err := s.SQLValue(ctx, query, vars)
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(value)
}

func (s *Stack) psql(ctx context.Context, statement string, vars map[string]string, flags ...string) (string, error) {
	cmd := []string{
		"sh", "-c", `printf '%s\n' "$0" | psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"`,
		statement,
	}

	cmd = append(cmd, flags...)

	for _, name := range slices.Sorted(maps.Keys(vars)) {
		cmd = append(cmd, "-v", name+"="+vars[name])
	}

	code, output, err := s.Service(ServicePostgres).Exec(ctx, cmd, tcexec.Multiplexed())
	if err != nil {
		return "", err
	}

	body, err := io.ReadAll(output)
	if err != nil {
		return "", err
	}

	if code != 0 {
		return "", fmt.Errorf("psql exited with %d: %s", code, body)
	}

	return string(body), nil
}

// ExpireCacheEntryIn sets the time the cache entry key has left to ttl, so the cache drops it on
// its own once ttl elapses. ctx bounds the exec. It returns an error when the stack runs no cache,
// the error of an exec that could not start or whose output could not be read, an error carrying
// the CLI's output when it exits non-zero, and an error when the cache holds no entry named key.
func (s *Stack) ExpireCacheEntryIn(ctx context.Context, key string, ttl time.Duration) error {
	return s.cacheCommand(ctx, "PEXPIRE", key, strconv.FormatInt(ttl.Milliseconds(), 10))
}

// CacheEntryTTL returns the time the cache entry key has left before the cache drops it. ctx
// bounds the exec. It returns an error when the stack runs no cache, the error of an exec that
// could not start or whose output could not be read, an error carrying the CLI's output when it
// exits non-zero, an error when the CLI replies anything but a count of milliseconds, an error when
// the cache holds no entry named key, and an error when the entry never expires.
func (s *Stack) CacheEntryTTL(ctx context.Context, key string) (time.Duration, error) {
	reply, err := s.cacheReply(ctx, "PTTL", key)
	if err != nil {
		return 0, err
	}

	left, err := strconv.ParseInt(reply, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("valkey-cli PTTL %s replied %q", key, reply)
	}

	switch left {
	case -2:
		return 0, fmt.Errorf("the cache holds no entry named %s", key)
	case -1:
		return 0, fmt.Errorf("the cache entry %s never expires", key)
	}

	return time.Duration(left) * time.Millisecond, nil
}

// HoldsCacheEntry reports whether the cache holds an entry named key. ctx bounds the exec. It
// returns the errors [Stack.ExpireCacheEntryIn] does, except the one for an absent key, and an
// error when the CLI replies anything but a count of 0 or 1.
func (s *Stack) HoldsCacheEntry(ctx context.Context, key string) (bool, error) {
	reply, err := s.cacheReply(ctx, "EXISTS", key)
	if err != nil {
		return false, err
	}

	switch reply {
	case "0":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, fmt.Errorf("valkey-cli EXISTS %s replied %q", key, reply)
	}
}

// CopyCacheEntry stores a copy of the cache entry from under the key to, with the time from has
// left. ctx bounds the exec. It returns the errors [Stack.ExpireCacheEntryIn] does, an error when
// the cache holds no entry named from, and an error when it already holds one named to.
func (s *Stack) CopyCacheEntry(ctx context.Context, from, to string) error {
	return s.cacheCommand(ctx, "COPY", from, to)
}

// DropCacheEntry deletes the cache entry key, which the cache may no longer hold because it expired
// on its own. ctx bounds the exec. It returns the errors [Stack.ExpireCacheEntryIn] does, except
// the one for an absent key, and an error when the CLI replies anything but a count of 0 or 1.
func (s *Stack) DropCacheEntry(ctx context.Context, key string) error {
	reply, err := s.cacheReply(ctx, "DEL", key)
	if err != nil {
		return err
	}

	if reply != "0" && reply != "1" {
		return fmt.Errorf("valkey-cli DEL %s replied %q", key, reply)
	}

	return nil
}

// MoveCachedTimeBack moves the time the cache entry key holds back by age, decoding and encoding it
// the way the server's cache does, and leaves the entry with no expiry. ctx bounds the execs. It
// returns the errors [Stack.ExpireCacheEntryIn] does, an error when the entry does not decode as a
// time or the moved time does not encode, and an error when the CLI does not acknowledge the write.
func (s *Stack) MoveCachedTimeBack(ctx context.Context, key string, age time.Duration) error {
	cache := s.Service(ServiceRedis)
	if cache == nil {
		return errors.New("the stack runs no cache")
	}

	stored, err := execOutput(ctx, cache, []string{"valkey-cli", "GET", key})
	if err != nil {
		return err
	}

	stored = bytes.TrimSuffix(stored, []byte("\n"))
	if len(stored) == 0 {
		return fmt.Errorf("the cache holds no entry named %s", key)
	}

	codec := rediscache.New(&rediscache.Options{})

	var at time.Time
	if err := codec.Unmarshal(stored, &at); err != nil {
		return err
	}

	moved, err := codec.Marshal(at.Add(-age))
	if err != nil {
		return err
	}

	var escaped strings.Builder
	for _, b := range moved {
		fmt.Fprintf(&escaped, `\%03o`, b)
	}

	reply, err := execOutput(ctx, cache, []string{"sh", "-c", `printf "$0" | valkey-cli -x SET "$1"`, escaped.String(), key})
	if err != nil {
		return err
	}

	if strings.TrimSpace(string(reply)) != "OK" {
		return fmt.Errorf("valkey-cli SET %s replied %q", key, reply)
	}

	return nil
}

func execOutput(ctx context.Context, c *tc.DockerContainer, cmd []string) ([]byte, error) {
	code, output, err := c.Exec(ctx, cmd, tcexec.Multiplexed())
	if err != nil {
		return nil, err
	}

	body, err := io.ReadAll(output)
	if err != nil {
		return nil, err
	}

	if code != 0 {
		return nil, fmt.Errorf("%s exited with %d: %s", cmd[0], code, body)
	}

	return body, nil
}

func (s *Stack) cacheCommand(ctx context.Context, args ...string) error {
	reply, err := s.cacheReply(ctx, args...)
	if err != nil {
		return err
	}

	if reply != "1" {
		return fmt.Errorf("valkey-cli %v changed nothing: it replied %q", args, reply)
	}

	return nil
}

func (s *Stack) cacheReply(ctx context.Context, args ...string) (string, error) {
	cache := s.Service(ServiceRedis)
	if cache == nil {
		return "", errors.New("the stack runs no cache")
	}

	body, err := execOutput(ctx, cache, append([]string{"valkey-cli"}, args...))
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(body)), nil
}

// NewUser creates a user via the server's admin CLI.
func (s *Stack) NewUser(ctx context.Context, username, email, password string) error {
	return s.Admin(ctx, "user", "create", username, password, email)
}

// NewNamespace creates a namespace via the server's admin CLI. Every namespace the product creates
// is new; see [Stack.NewLegacyNamespace] for a legacy one. It returns the error of an exec that
// could not run, and an error carrying the CLI's output when the CLI exits non-zero.
func (s *Stack) NewNamespace(ctx context.Context, owner, name, tenant string) error {
	return s.Admin(ctx, "namespace", "create", name, owner, tenant)
}

//go:embed legacy_namespace.sql
var legacyNamespaceSQL string

// NewLegacyNamespace writes a legacy namespace the way the migrations leave one the admin CLI of
// the stack's edition created before namespaces were new: the namespace row with legacy set, the
// edition's device limit and login announcement, the owner's membership, the two system
// provisioning keys and no access policy. No product path creates one, so it writes the rows
// directly. The owner must exist. It returns an error when the stack's SHELLHUB_EDITION is not an
// edition, and the errors [Stack.SQL] does otherwise.
func (s *Stack) NewLegacyNamespace(ctx context.Context, owner, name, tenant string) error {
	edition, err := ParseEdition(s.envs["SHELLHUB_EDITION"])
	if err != nil {
		return err
	}

	maxDevices := models.NamespaceUnlimitedDevices
	if edition.profile().cloud {
		maxDevices = models.NamespaceFreeDevices
	}

	_, err = s.SQL(ctx, legacyNamespaceSQL, map[string]string{
		"owner":        owner,
		"name":         name,
		"tenant":       tenant,
		"max_devices":  strconv.Itoa(maxDevices),
		"announcement": envs.AnnouncementFor(envs.Edition(edition)),
	})

	return err
}

// NewMember adds a user to a namespace with the given role via the server's admin CLI.
func (s *Stack) NewMember(ctx context.Context, username, namespace, role string) error {
	return s.Admin(ctx, "namespace", "member", "add", username, namespace, role)
}

// SetUserPassword sets a user's password via the server's admin CLI, which revokes every token the
// user holds. It returns an error when the command cannot run or exits non-zero, as when the user
// does not exist.
func (s *Stack) SetUserPassword(ctx context.Context, username, password string) error {
	return s.Admin(ctx, "user", "password", username, password)
}

// RemoveMember removes a user from a namespace via the server's admin CLI, a process apart from the
// server that holds the tunnels of the devices the user paired.
func (s *Stack) RemoveMember(ctx context.Context, username, namespace string) error {
	return s.Admin(ctx, "namespace", "member", "remove", username, namespace)
}

// DeleteNamespace deletes the namespace named name via the server's admin CLI, a process apart
// from the server that holds the namespace's tunnels.
func (s *Stack) DeleteNamespace(ctx context.Context, name string) error {
	return s.Admin(ctx, "namespace", "delete", name)
}

// APIPublicKey returns the key the server verifies tokens with, read from the server container, so
// it is the key the running server holds whatever directory the caller runs from. It returns an
// error when the file is missing or does not hold a PEM-encoded RSA public key.
func (s *Stack) APIPublicKey(ctx context.Context) (*rsa.PublicKey, error) {
	reader, err := s.Service(ServiceServer).CopyFileFromContainer(ctx, "/run/secrets/api_public_key")
	if err != nil {
		return nil, err
	}

	defer reader.Close() //nolint:errcheck // the key is already read; close is best-effort

	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("the API public key is not PEM-encoded")
	}

	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	public, ok := key.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("the API public key is a %T, not an RSA key", key)
	}

	return public, nil
}

// AwaitAPI polls GET /api/info until the server returns 200 or the context is cancelled.
func (s *Stack) AwaitAPI(ctx context.Context) error {
	deadline := time.After(3 * time.Minute)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return fmt.Errorf("API at %s did not become ready in 3 minutes", s.BaseURL())
		case <-ticker.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL()+"/api/info", nil)
			if err != nil {
				return err
			}

			resp, err := http.DefaultClient.Do(req)
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
	}
}

// AwaitLogin polls POST /api/login until the server accepts the credentials or the context
// is cancelled.
func (s *Stack) AwaitLogin(ctx context.Context, username, password string) (*models.UserAuthResponse, error) {
	deadline := time.After(1 * time.Minute)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	var lastErr error
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline:
			return nil, fmt.Errorf("login for %q did not succeed in 1 minute: %w", username, lastErr)
		case <-ticker.C:
			auth := new(models.UserAuthResponse)
			resp, err := s.R(ctx).
				SetBody(map[string]string{"username": username, "password": password}).
				SetResult(auth).
				Post("/api/login")
			if err != nil {
				lastErr = err

				continue
			}

			if resp.StatusCode() != http.StatusOK {
				lastErr = fmt.Errorf("login returned %d", resp.StatusCode())

				continue
			}

			return auth, nil
		}
	}
}

// Logs writes the combined container logs of every known service to w.
func (s *Stack) Logs(ctx context.Context, w io.Writer) error {
	for svc, c := range s.services {
		if c == nil {
			continue
		}

		reader, err := c.Logs(ctx)
		if err != nil {
			return fmt.Errorf("logs for %s: %w", svc, err)
		}

		if _, err := io.Copy(w, reader); err != nil {
			_ = reader.Close()

			return fmt.Errorf("reading logs for %s: %w", svc, err)
		}

		_ = reader.Close()
	}

	return nil
}

func stackArtifacts(stack string) ([]string, error) {
	license, err := licenseFilePath(stack)
	if err != nil {
		return nil, err
	}

	geoIP, err := geoIPDir(stack)
	if err != nil {
		return nil, err
	}

	tls, err := tlsDir(stack)
	if err != nil {
		return nil, err
	}

	acme, err := acmeDir(stack)
	if err != nil {
		return nil, err
	}

	mcpMetadata, err := mcpMetadataDir(stack)
	if err != nil {
		return nil, err
	}

	return []string{license, geoIP, tls, acme, mcpMetadata}, nil
}

func removeArtifacts(paths []string) error {
	var errs []error
	for _, path := range paths {
		errs = append(errs, os.RemoveAll(path))
	}

	return errors.Join(errs...)
}
