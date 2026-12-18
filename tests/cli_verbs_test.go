package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cliBinary struct {
	path string
	dir  string
	env  []string
}

func buildCLI(t *testing.T) *cliBinary {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "shellhub")

	build := exec.CommandContext(t.Context(), "go", "build", "-o", path, ".") //nolint:gosec // the output path is this test's temporary directory
	build.Dir = filepath.Join("..", "client")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")

	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	opener := filepath.Join(dir, "bin", "xdg-open")
	require.NoError(t, os.MkdirAll(filepath.Dir(opener), 0o700))
	require.NoError(t, os.WriteFile(opener, []byte("#!/bin/sh\nprintf '%s' \"$1\" > "+filepath.Join(dir, "opened")+"\n"), 0o700)) //nolint:gosec // the fake browser must be executable

	return &cliBinary{
		path: path,
		dir:  dir,
		env: []string{
			"HOME=" + filepath.Join(dir, "home"),
			"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
			"PATH=" + filepath.Dir(opener) + ":" + os.Getenv("PATH"),
		},
	}
}

func (c *cliBinary) command(ctx context.Context, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, c.path, args...) //nolint:gosec // the CLI this test built
	command.Env = c.env

	return command
}

func (c *cliBinary) run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	command := c.command(t.Context(), args...)
	command.Stdout, command.Stderr = &stdout, &stderr

	err := command.Run()
	if exit := new(exec.ExitError); errors.As(err, &exit) {
		return stdout.String(), stderr.String(), exit.ExitCode()
	}

	require.NoError(t, err)

	return stdout.String(), stderr.String(), 0
}

func (c *cliBinary) login(t *testing.T, compose *environment.DockerCompose, tenants ...string) {
	t.Helper()

	var output bytes.Buffer

	login := c.command(t.Context(), "login", compose.BaseURL())
	login.Stdout, login.Stderr = &output, &output
	require.NoError(t, login.Start())

	var opened string

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		data, err := os.ReadFile(filepath.Join(c.dir, "opened"))
		assert.NoError(tt, err)
		opened = string(data)
		assert.NotEmpty(tt, opened)
	}, 30*time.Second, 100*time.Millisecond, "the CLI opens the browser on the authorize URL")

	authorize, err := url.Parse(opened)
	require.NoError(t, err)

	params := map[string]string{}
	for key := range authorize.Query() {
		params[key] = authorize.Query().Get(key)
	}

	resp := authorizeRequest(t, compose, params)
	require.Equal(t, http.StatusFound, resp.StatusCode(), resp.String())

	requestID, ok := strings.CutPrefix(resp.Header().Get("Location"), "/authorize/")
	require.True(t, ok, resp.Header().Get("Location"))

	var decision struct {
		RedirectURI string `json:"redirect_uri"`
	}
	resp, err = compose.R(t.Context()).SetBody(map[string]any{"namespaces": tenants}).SetResult(&decision).Post("/api/oauth/requests/" + requestID + "/allow")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	callback, err := http.NewRequestWithContext(t.Context(), http.MethodGet, decision.RedirectURI, nil)
	require.NoError(t, err)

	response, err := withoutRedirects.Do(callback)
	require.NoError(t, err)
	_ = response.Body.Close()

	require.NoError(t, login.Wait(), output.String())
	require.Contains(t, output.String(), "Logged in", output.String())
}

func TestCLIVerbs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	compose := newSSHEnvironment(t, ctx, newNamespace)
	_, device := startAcceptedAgent(t, ctx, compose)

	grant(t, compose, &requests.AccessPolicyCreate{
		Name:    "owners-reach",
		Subject: roleSubject(authorizer.RoleOwner),
		Filter:  requests.AccessPolicyFilter{All: true},
		Logins:  []string{"*"},
	})

	cli := buildCLI(t)
	cli.login(t, compose, ShellHubNamespace)

	target := ShellHubAgentUsername + "@" + ShellHubNamespaceName + "." + device.Name

	t.Run("exec runs a command on the device and exits with its status", func(t *testing.T) {
		stdout, stderr, code := cli.run(t, "exec", target, "--", "echo ran on $(hostname); exit 3")
		assert.Equal(t, 3, code, stderr)
		assert.Contains(t, stdout, "ran on ")
	})

	t.Run("exec reaches the device through /ssh/jump over HTTPS too", func(t *testing.T) {
		cli.forceHTTPS(t)

		stdout, stderr, code := cli.run(t, "exec", target, "--", "echo over https")
		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, "over https\n", stdout)
	})

	t.Run("cp copies a file to the device and back", func(t *testing.T) {
		local := filepath.Join(t.TempDir(), "payload")
		require.NoError(t, os.WriteFile(local, []byte("the device keeps it\n"), 0o600))

		_, stderr, code := cli.run(t, "cp", local, target+":/tmp/payload")
		require.Equal(t, 0, code, stderr)

		back := filepath.Join(t.TempDir(), "back")

		_, stderr, code = cli.run(t, "cp", target+":/tmp/payload", back)
		require.Equal(t, 0, code, stderr)

		data, err := os.ReadFile(back) //nolint:gosec // a file this test wrote
		require.NoError(t, err)
		assert.Equal(t, "the device keeps it\n", string(data))
	})

	t.Run("port-forward reaches a port on the device, in the background, until stopped", func(t *testing.T) {
		t.Cleanup(func() { _ = cli.command(context.WithoutCancel(t.Context()), "port-forward", "stop", "--all").Run() })

		stdout, stderr, code := cli.run(t, "port-forward", "-f", target, ":80")
		require.Equal(t, 0, code, stderr)

		local, _, found := strings.Cut(firstLine(stdout), " -> ")
		require.True(t, found, stdout)

		status, err := probe(t, local)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, status, "the device's own port 80 answers through the forward")

		listed, _, code := cli.run(t, "port-forward", "ls")
		require.Equal(t, 0, code)
		assert.Contains(t, listed, local)
		assert.Contains(t, listed, "background")

		_, stderr, code = cli.run(t, "port-forward", "stop", "--all")
		require.Equal(t, 0, code, stderr)

		_, err = probe(t, local)
		assert.Error(t, err, "a stopped forward no longer listens")
	})

	t.Run("device accept takes the code a tenant-less agent prints and the agent connects", func(t *testing.T) {
		agent := startAgent(t, t.Context(), compose, NewAgentContainerUnpaired(), NewAgentContainerWithHostname("cli-accepted"))
		code := awaitAgentPairingCode(t, agent)

		stdout, stderr, exit := cli.run(t, "device", "accept", code, "-o", "json")
		require.Equal(t, 0, exit, stderr)
		assert.Contains(t, stderr, "cli-accepted", "the device is described before it is accepted")

		var accepted struct {
			UID       string `json:"uid"`
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
			Tenant    string `json:"tenant"`
		}
		require.NoError(t, json.Unmarshal([]byte(stdout), &accepted), stdout)
		assert.Equal(t, "cli-accepted", accepted.Name)
		assert.Equal(t, ShellHubNamespaceName, accepted.Namespace)
		assert.Equal(t, ShellHubNamespace, accepted.Tenant)
		assert.NotEmpty(t, accepted.UID)

		assert.Equal(t, ShellHubNamespace, awaitAgentConnected(t, agent), "the agent learns its tenant and connects")
	})
}

func probe(t *testing.T, address string) (int, error) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/api/info", nil)
	require.NoError(t, err)

	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request) //nolint:exhaustruct // only the timeout is set
	if err != nil {
		return 0, err
	}

	_ = response.Body.Close()

	return response.StatusCode, nil
}

func (c *cliBinary) forceHTTPS(t *testing.T) {
	t.Helper()

	path := filepath.Join(c.dir, "config", "shellhub", "session.json")

	data, err := os.ReadFile(path) //nolint:gosec // the session the CLI wrote
	require.NoError(t, err)

	t.Cleanup(func() { require.NoError(t, os.WriteFile(path, data, 0o600)) }) //nolint:gosec // the session the CLI wrote

	var stored map[string]any
	require.NoError(t, json.Unmarshal(data, &stored))

	stored["transport"] = "https"

	forced, err := json.Marshal(stored)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, forced, 0o600))
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")

	return line
}
