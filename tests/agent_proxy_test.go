package main

import (
	"context"
	"io"
	"log"
	"net/url"
	"testing"

	"github.com/moby/moby/client"
	"github.com/shellhub-io/shellhub/pkg/testimage"
	"github.com/shellhub-io/shellhub/pkg/testrun"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcnetwork "github.com/testcontainers/testcontainers-go/network"
)

const (
	proxyAlias = "proxy"
	proxyUser  = "agent"
)

func isolatedNetwork(t *testing.T) string {
	t.Helper()

	isolated, err := tcnetwork.New(t.Context(), tcnetwork.WithInternal(), tcnetwork.WithLabels(run.Labels()))
	require.NoError(t, err)

	t.Cleanup(func() { _ = isolated.Remove(context.Background()) })

	return isolated.Name
}

func startTinyproxy(t *testing.T, compose *environment.DockerCompose, isolated string, credentials *url.Userinfo) {
	t.Helper()

	buildArgs, err := testimage.BuildArgs("..")
	require.NoError(t, err)

	env := map[string]string{}
	if credentials != nil {
		password, _ := credentials.Password()
		env["PROXY_USER"] = credentials.Username()
		env["PROXY_PASSWORD"] = password
	}

	request := testcontainers.GenericContainerRequest{
		Started: true,
		Logger:  log.New(io.Discard, "", log.LstdFlags),

		Repo:      "tinyproxy",
		Tag:       "test",
		Context:   "cmd/tinyproxy",
		KeepImage: true,
		BuildArgs: buildArgs,
		BuildOptionsModifier: func(options *client.ImageBuildOptions) {
			options.Labels = map[string]string{testrun.RunLabel: run.ID()}
		},
		Labels:         run.Labels(),
		Env:            env,
		Networks:       []string{stackNetwork(t, compose), isolated},
		NetworkAliases: map[string][]string{isolated: {proxyAlias}},
	}

	c, err := testcontainers.GenericContainer(t.Context(), request)
	require.NoError(t, err)

	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
}

func behindProxy(isolated string, credentials *url.Userinfo) (func(*testcontainers.ContainerRequest), NewAgentContainerOption) {
	proxyURL := url.URL{Scheme: "http", User: credentials, Host: proxyAlias + ":8888"}

	place := func(req *testcontainers.ContainerRequest) {
		req.HostConfigModifier = nil
		req.Networks = []string{isolated}
	}

	configure := func(envs map[string]string) {
		envs["SHELLHUB_SERVER_ADDRESS"] = "http://" + string(environment.ServiceServer)
		envs["SHELLHUB_ALLOW_INSECURE_SERVER"] = "true"
		envs["HTTP_PROXY"] = proxyURL.String()
	}

	return place, configure
}

func TestAgentThroughAProxy(t *testing.T) {
	t.Parallel()

	compose := newSSHEnvironment(t, t.Context(), legacyNamespace)

	t.Run("the agent enrolls through the proxy and the server records it as proxied", func(t *testing.T) {
		isolated := isolatedNetwork(t)
		startTinyproxy(t, compose, isolated, nil)

		place, configure := behindProxy(isolated, nil)
		agent := startCustomAgent(t, t.Context(), compose, place, configure, NewAgentContainerWithHostname("behind-proxy"))

		environment.AwaitLogContains(t, agent, `proxy="http://proxy:8888"`)

		device := acceptDeviceNamed(t, compose, "behind-proxy")

		require.NotNil(t, device.Info)
		require.NotNil(t, device.Info.Proxied)
		assert.True(t, *device.Info.Proxied)
	})

	t.Run("a wrong proxy password is logged as a proxy refusal and the right one enrolls", func(t *testing.T) {
		isolated := isolatedNetwork(t)
		startTinyproxy(t, compose, isolated, url.UserPassword(proxyUser, "right"))

		place, configure := behindProxy(isolated, url.UserPassword(proxyUser, "wrong"))
		refused := startCustomAgent(t, t.Context(), compose, place, configure, NewAgentContainerWithHostname("wrong-proxy-password"))

		environment.AwaitLogContains(t, refused, "The proxy refused the connection, retrying")
		environment.AwaitLogContains(t, refused, `proxy="http://agent:xxxxx@proxy:8888"`)

		place, configure = behindProxy(isolated, url.UserPassword(proxyUser, "right"))
		startCustomAgent(t, t.Context(), compose, place, configure, NewAgentContainerWithHostname("right-proxy-password"))

		acceptDeviceNamed(t, compose, "right-proxy-password")

		resp, err := compose.R(t.Context()).SetQueryParam("per_page", "100").Get("/api/devices")
		require.NoError(t, err)
		assert.NotContains(t, resp.String(), "wrong-proxy-password")

		logs, err := refused.Logs(t.Context())
		require.NoError(t, err)

		content, err := io.ReadAll(logs)
		require.NoError(t, logs.Close())
		require.NoError(t, err)
		assert.NotContains(t, string(content), "agent:wrong@")
	})
}
