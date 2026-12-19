package environment

import (
	"context"
	"errors"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/stretchr/testify/require"
)

// DockerComposeConfigurator collects the environment a test stack needs before it is brought
// up. Ports and network names are randomised so that concurrent test binaries do not collide.
type DockerComposeConfigurator struct {
	cfg Config
	t   *testing.T
}

// New creates a new [DockerComposeConfigurator] whose stacks belong to run. By default, it reads
// from the .env file, but it assigns random values for ports and network to avoid collision
// errors. Use [DockerComposeConfigurator.Up] to build the instance, initiating a [DockerCompose]
// instance.
func New(t *testing.T, run *Run) *DockerComposeConfigurator {
	t.Helper()

	return &DockerComposeConfigurator{
		cfg: Config{
			Edition:  EditionCommunity,
			HTTPPort: ReservePort(t),
			SSHPort:  ReservePort(t),
			Network:  "shellhub_network_" + uuid.Generate(),
			Run:      run,
		},
		t: t,
	}
}

// WithEnv sets name to value in the environment the stack is brought up with, over the .env
// files. A variable reaches a service only where the compose file passes it on.
func (dcc *DockerComposeConfigurator) WithEnv(name, value string) *DockerComposeConfigurator {
	if dcc.cfg.Envs == nil {
		dcc.cfg.Envs = make(map[string]string)
	}

	dcc.cfg.Envs[name] = value

	return dcc
}

// WithEdition brings the stack up as edition instead of the community edition. An enterprise or
// cloud edition builds from the cloud source, so Up fails the test when CloudDir holds no go.mod,
// and a cloud edition also when it holds no docker-compose.yml. When
// SHELLHUB_E2E_SKIP_WITHOUT_CLOUD_SOURCE is "true", Up skips the test instead of failing it when
// CloudDir holds no go.mod.
func (dcc *DockerComposeConfigurator) WithEdition(edition Edition) *DockerComposeConfigurator {
	dcc.cfg.Edition = edition

	return dcc
}

// WithLicense makes the server load license from its license file on startup, in place of
// [FullLicense]. It needs an enterprise or cloud stack whose run issues licenses, see
// [StartRun]; Up fails the test otherwise, and when [DockerComposeConfigurator.WithoutLicense]
// is set too.
func (dcc *DockerComposeConfigurator) WithLicense(license License) *DockerComposeConfigurator {
	dcc.cfg.License = &license

	return dcc
}

// WithoutLicense starts the server with no license file, so it loads none on startup. It needs an
// enterprise or cloud stack; Up fails the test otherwise.
func (dcc *DockerComposeConfigurator) WithoutLicense() *DockerComposeConfigurator {
	dcc.cfg.Unlicensed = true

	return dcc
}

// WithEveryAddressAt gives the server a GeoIP database that places every address, private ones
// included, at location. It needs an enterprise or cloud stack; Up fails the test otherwise.
func (dcc *DockerComposeConfigurator) WithEveryAddressAt(location Location) *DockerComposeConfigurator {
	dcc.cfg.Located = &location

	return dcc
}

// WithAutoSSL serves the gateway over HTTPS too, on a port reserved for it, which
// [DockerCompose.HTTPSAddress] names. The gateway then redirects a plain HTTP request to the
// instance's domain to HTTPS on port 443, which the stack does not publish, so a client of
// [DockerCompose.R] reaches no API route.
func (dcc *DockerComposeConfigurator) WithAutoSSL() *DockerComposeConfigurator {
	dcc.cfg.AutoSSL = true
	dcc.cfg.HTTPSPort = ReservePort(dcc.t)

	return dcc
}

// WithACMEDNS serves the gateway over HTTPS too, on a port reserved for it, with certificates from
// a Pebble ACME server in the stack, and has it prove the web endpoint wildcard over DNS-01 through
// an acme-dns server, see [Config.ACMEDNS]. The web endpoint domain is then
// [ACMEDNSWebEndpointsDomain]. The gateway redirects a plain HTTP request to the instance's domain
// as [DockerComposeConfigurator.WithAutoSSL] has it do.
func (dcc *DockerComposeConfigurator) WithACMEDNS() *DockerComposeConfigurator {
	dcc.cfg.ACME = true
	dcc.cfg.ACMEDNS = true
	dcc.cfg.HTTPSPort = ReservePort(dcc.t)

	return dcc
}

// WithCronTrigger publishes the stack's redis on a port reserved for it, so [DockerCompose.RunCron]
// can reach the queue the server schedules its cron jobs on. Without it redis takes whatever port
// the daemon picks, which the test neither knows nor, under rootless Docker, can reach.
func (dcc *DockerComposeConfigurator) WithCronTrigger() *DockerComposeConfigurator {
	return dcc.WithEnv(redisPortEnv, ReservePort(dcc.t))
}

// WithMCPOAuthClientMetadata serves an AI client's metadata document inside the stack, see
// [Config.MCPOAuthClientMetadata].
func (dcc *DockerComposeConfigurator) WithMCPOAuthClientMetadata() *DockerComposeConfigurator {
	dcc.cfg.MCPOAuthClientMetadata = true

	return dcc
}

// WithTelemetryCollector runs image as the stack's telemetry collector, up before the server, and
// turns telemetry on against it, see [Config.TelemetryCollectorImage]. Reach it through
// [ServiceTelemetryCollector].
func (dcc *DockerComposeConfigurator) WithTelemetryCollector(image string) *DockerComposeConfigurator {
	dcc.cfg.TelemetryCollectorImage = image

	return dcc
}

// Up initiates the ShellHub instance, blocking until all services are in the running or
// healthy state. The first successful Up in a run builds the server and ui images;
// every later Up starts from those images and fails if they were removed in between.
//
// It returns a [DockerCompose], which is a ShellHub Docker environment, calling
// [assert.FailNow] if an error arises, and takes the stack down with [DockerCompose.Down] when the
// test ends. A stack that fails to come up leaves its containers' logs in .stack/<test name>.log
// under the tests directory, as [DockerCompose.Down] does for a failed test. It skips the test,
// and builds nothing, for an enterprise or cloud stack without the cloud source when
// SHELLHUB_E2E_SKIP_WITHOUT_CLOUD_SOURCE is "true", see [DockerComposeConfigurator.WithEdition].
func (dcc *DockerComposeConfigurator) Up(ctx context.Context) *DockerCompose {
	dcc.cfg.FailureLog = stackLogPath(dcc.t.Name())

	stack, err := Up(ctx, dcc.cfg)
	if errors.Is(err, errCloudSourceSkipped) {
		dcc.t.Skip(err.Error())
	}

	require.NoError(dcc.t, err)

	dc := &DockerCompose{
		setupT: dcc.t,
		stack:  stack,
	}
	dcc.t.Cleanup(dc.Down)

	return dc
}
