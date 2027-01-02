package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"golang.org/x/crypto/ssh"
	"golang.org/x/net/websocket"
)

const (
	engineImage = "docker:29.10.2-dind"

	shopCompose = `services:
  web:
    image: alpine:3.22
    command: sleep 3600
    init: true
    environment: {REVISION: "$REVISION"}
    volumes: ["data:/data"]
volumes:
  data:
`

	sshClientConfig = `Host *
  IdentityFile /root/.ssh/id
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
`
)

// TestContainerAccess covers a person whose container policy opens a device's containers and who has no
// access policy, using the docker CLI against an engine of the test's own. The device holds two Compose
// projects and the container policy names one. That project works as it does locally, the other
// does not exist for that person, and a shell, a command, SFTP and a port forward are refused. A device whose operator turned containers off refuses the same person with the reason.
// The rules on each engine call are covered next to the proxy.
func TestContainerAccess(t *testing.T) {
	t.Parallel()

	compose := newSSHEnvironment(t, t.Context(), newNamespace)

	engine := startDeviceEngine(t)
	engine.run(t, "docker run -d --init --name bank-web-1 --label com.docker.compose.project=bank alpine:3.22 sleep 3600")

	startCustomAgent(t, t.Context(), compose, engine.share)
	device := acceptPendingDevice(t, compose)

	key, private := newDockerIdentity(t, compose)

	resp, err := compose.R(t.Context()).SetBody(&requests.ContainerPolicyCreate{
		Name:       "shop",
		Subject:    requests.ContainerPolicySubject{Type: "api-key", Values: []string{key}},
		Filter:     requests.AccessPolicyFilter{All: true},
		Labels:     map[string]string{"com.docker.compose.project": "shop"},
		Operations: []string{"exec", "operate", "manage"},
	}).Post("/api/container-policies")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	docker := startDockerCLI(t, compose, private)
	docker.host = loginSSHID(tunnelproto.DockerUser, device)

	t.Run("the device reports the engine it can reach", func(t *testing.T) {
		reported := new(models.Device)

		resp, err := compose.R(t.Context()).SetResult(reported).Get("/api/devices/" + device.UID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
		assert.True(t, reported.Info.DockerEngine)
	})

	t.Run("compose brings the project up and leaves the other one out of sight", func(t *testing.T) {
		docker.run(t, "REVISION=1 docker compose -p shop -f /shop.yml up -d")

		assert.Equal(t, "shop-web-1", docker.run(t, "docker ps --format '{{.Names}}'"))

		for _, command := range []string{"docker exec bank-web-1 id", "docker logs bank-web-1", "docker stop bank-web-1", "docker inspect bank-web-1"} {
			output, code := docker.try(t, command)
			assert.NotZero(t, code, command)
			assert.Contains(t, strings.ToLower(output), "no such", command)
		}

		assert.Equal(t, "true", engine.run(t, "docker inspect bank-web-1 --format '{{.State.Running}}'"))
	})

	t.Run("exec carries the exit status and the output that follows a closed stdin", func(t *testing.T) {
		_, code := docker.try(t, "docker exec shop-web-1 sh -c 'exit 7'")
		assert.Equal(t, 7, code)

		assert.Equal(t, "late", docker.run(t, "echo ignored | docker exec -i shop-web-1 sh -c 'cat > /dev/null; sleep 3; echo late'"))
	})

	t.Run("a container is not entered while another gives its processes the host's files", func(t *testing.T) {
		engine.run(t, "docker run -d --name probe --pid container:shop-web-1 -v /:/host:ro alpine:3.22 sleep 3600")

		output, code := docker.try(t, "docker exec shop-web-1 true")
		assert.NotZero(t, code)
		assert.Contains(t, output, "its processes shared with a container that reaches the host")
		assert.NotContains(t, output, "probe")

		engine.run(t, "docker rm -f probe")
		docker.run(t, "docker exec shop-web-1 true")
	})

	t.Run("a large file survives the way in and out", func(t *testing.T) {
		docker.run(t, "dd if=/dev/urandom of=/tmp/in bs=1M count=20 2>/dev/null && docker cp -q /tmp/in shop-web-1:/tmp/in && docker cp -q shop-web-1:/tmp/in /tmp/out && cmp /tmp/in /tmp/out")
	})

	t.Run("a container created without a label gets the policy's", func(t *testing.T) {
		id := docker.run(t, "docker run -d alpine:3.22 true")
		assert.Equal(t, "shop", engine.run(t, "docker inspect "+id+` --format '{{index .Config.Labels "com.docker.compose.project"}}'`))

		docker.run(t, "docker rm -f "+id)
	})

	t.Run("a container that would escape the policy is not created", func(t *testing.T) {
		for _, options := range []string{"--label com.docker.compose.project=bank", "--label com.docker.compose.project=shop -v /:/host", "--label com.docker.compose.project=shop --privileged"} {
			output, code := docker.try(t, "docker run --rm "+options+" alpine:3.22 true")
			assert.NotZero(t, code, options)
			assert.Contains(t, output, "shellhub: ", options)
		}
	})

	t.Run("a client killed while it follows logs leaves no connection on the device", func(t *testing.T) {
		const connections = "grep -c ' 03 .*docker.sock' /proc/net/unix || true"

		idle := engine.run(t, connections)

		_, code := docker.try(t, "timeout -s KILL 3 docker logs -f shop-web-1")
		require.NotZero(t, code)

		require.EventuallyWithT(t, func(tt *assert.CollectT) {
			assert.Equal(tt, idle, engine.run(t, connections))
		}, 30*time.Second, time.Second)
	})

	t.Run("compose recreates the container and takes the project down", func(t *testing.T) {
		docker.run(t, "REVISION=2 docker compose -p shop -f /shop.yml up -d")
		assert.Equal(t, "2", docker.run(t, "docker exec shop-web-1 printenv REVISION"))

		docker.run(t, "docker compose -p shop -f /shop.yml down -v")
		assert.Equal(t, "bank-web-1", engine.run(t, "docker ps -a --format '{{.Names}}'"))
	})

	t.Run("the connection gives no shell, command, SFTP or port forward, and a user of the device none at all", func(t *testing.T) {
		signer, err := ssh.ParsePrivateKey(private)
		require.NoError(t, err)

		as := func(user string) *ssh.ClientConfig {
			return &ssh.ClientConfig{
				User:            loginSSHID(user, device),
				Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			}
		}

		_, err = ssh.Dial("tcp", compose.SSHAddress(), as(ShellHubAgentUsername))
		require.Error(t, err)

		conn, err := ssh.Dial("tcp", compose.SSHAddress(), as(tunnelproto.DockerUser))
		require.NoError(t, err)

		defer conn.Close()

		for request, start := range map[string]func(*ssh.Session) error{
			"shell":   (*ssh.Session).Shell,
			"command": func(s *ssh.Session) error { return s.Start("id") },
			"sftp":    func(s *ssh.Session) error { return s.RequestSubsystem("sftp") },
		} {
			session, err := conn.NewSession()
			require.NoError(t, err, request)
			require.Error(t, start(session), request)

			_ = session.Close()
		}

		_, err = conn.Dial("tcp", "127.0.0.1:22")
		require.Error(t, err, "port forward")
	})

	t.Run("what was done is on record, and none of it among the sessions", func(t *testing.T) {
		activities := []models.ContainerActivity{}

		resp, err := compose.R(t.Context()).SetResult(&activities).Get("/api/container-activities?per_page=100&filters[container_name][contains]=web")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		found := func(match func(models.ContainerActivity) bool) *models.ContainerActivity {
			i := slices.IndexFunc(activities, match)
			require.GreaterOrEqual(t, i, 0, resp.String())

			return &activities[i]
		}

		late := found(func(a models.ContainerActivity) bool { return strings.Contains(a.Command, "echo late") })
		require.NotNil(t, late.EndedAt)
		assert.GreaterOrEqual(t, late.EndedAt.Sub(late.StartedAt), 3*time.Second, "an exec lasts as long as its command")
		assert.Equal(t, models.Principal{Kind: models.PrincipalAPIKey, ID: key}, late.Principal)
		assert.Equal(t, "shop-web-1", late.ContainerName)
		assert.Equal(t, device.Name, late.DeviceName)

		refused := found(func(a models.ContainerActivity) bool {
			return a.Action == "container stop" && a.Outcome == models.ContainerActivityRefused
		})
		assert.Equal(t, "bank-web-1", refused.ContainerName)

		sessions := []models.Session{}

		require.EventuallyWithT(t, func(tt *assert.CollectT) {
			resp, err := compose.R(t.Context()).SetResult(&sessions).Get("/api/sessions")
			assert.NoError(tt, err)
			assert.Equal(tt, http.StatusOK, resp.StatusCode())
			assert.Empty(tt, sessions)
			assert.Equal(tt, "0", resp.Header().Get("X-Total-Count"))
		}, 10*time.Second, time.Second)
	})

	t.Run("a device with containers turned off says so", func(t *testing.T) {
		startCustomAgent(t, t.Context(), compose, engine.share, func(envs map[string]string) { envs["SHELLHUB_CONTAINERS"] = "false" })
		off := acceptPendingDevice(t, compose)

		docker.host = loginSSHID(tunnelproto.DockerUser, off)

		output, code := docker.try(t, "docker ps")
		assert.NotZero(t, code)
		assert.Contains(t, output, "containers are turned off on this device")
	})

	t.Run("the console's API lists, follows and enters a container as the owner", func(t *testing.T) {
		engine.run(t, "docker run -d --init --name bank-log-1 alpine:3.22 sh -c 'echo hello from the log; sleep 3600'")

		type listed struct{ ID, Name, State string }

		const list = "/api/containers"

		browser, publicKey := newBrowserSigner(t)
		resp, err := compose.R(t.Context()).Get(list)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		serverTime, err := http.ParseTime(resp.Header().Get("Date"))
		require.NoError(t, err)

		signed := func(method, target string) *resty.Request {
			return compose.R(t.Context()).SetHeader("X-ShellHub-Signature", signRequest(t, browser, method, target, serverTime))
		}

		var id string

		awaitState := func(state string) {
			target := list + "?search=bank-log&device_uid=" + device.UID

			require.EventuallyWithT(t, func(tt *assert.CollectT) {
				containers := []listed{}

				resp, err := compose.R(t.Context()).SetResult(&containers).Get(target)
				require.NoError(tt, err)
				require.Len(tt, containers, 1, resp.String())
				require.Equal(tt, state, containers[0].State)

				id = containers[0].ID
			}, 30*time.Second, 500*time.Millisecond, "the agent reports each change on its own")
		}

		awaitState("running")

		hosts := []models.ContainerHost{}
		resp, err = compose.R(t.Context()).SetResult(&hosts).Get("/api/containers/hosts")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
		at := slices.IndexFunc(hosts, func(h models.ContainerHost) bool { return h.DeviceUID == device.UID })
		require.GreaterOrEqual(t, at, 0, resp.String())

		assert.True(t, hosts[at].CanConnect)

		base := "/api/devices/" + device.UID + "/containers/" + id

		resp, err = signed(http.MethodPost, base+"/terminal").Post(base + "/terminal")
		require.NoError(t, err)
		require.Equal(t, http.StatusPreconditionRequired, resp.StatusCode(), resp.String())

		enrollIdentity(t.Context(), t, compose, publicKey)

		ticket := struct{ Token string }{}
		resp, err = signed(http.MethodPost, base+"/terminal").SetResult(&ticket).Post(base + "/terminal")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		first := openContainerTerminal(t, compose, "token="+ticket.Token)
		first.types(t, "export KEPT=yes; stty size\n")
		first.awaits(t, "24 80")
		require.NoError(t, first.socket.Close())

		resp, err = compose.R(t.Context()).SetBody(map[string]string{"session": first.uid}).SetResult(&ticket).Post("/ws/ssh/session/resume")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		second := openContainerTerminal(t, compose, "offset=0&token="+ticket.Token)
		second.types(t, "echo still $KEPT; exit\n")
		second.awaits(t, "still yes")

		resp, err = signed(http.MethodPost, base+"/stop").Post(base + "/stop")
		require.NoError(t, err)
		require.Equal(t, http.StatusNoContent, resp.StatusCode(), resp.String())

		awaitState("exited")

		resp, err = signed(http.MethodGet, base+"/logs").Get(base + "/logs")
		require.NoError(t, err)
		assert.Equal(t, "hello from the log", resp.String())

		engine.run(t, "docker rm -f bank-log-1")
	})

	t.Run("the CLI runs docker as the owner, directly and through a context", func(t *testing.T) {
		cli := buildCLI(t)
		cli.login(t, compose, ShellHubNamespace)

		docker.run(t, "mkdir -p "+filepath.Dir(cli.dir))
		require.NoError(t, docker.container.CopyDirToContainer(t.Context(), cli.dir, cli.dir, 0o700))

		shellhub := "env -u DOCKER_HOST " + strings.Join(cli.env[:2], " ") + " " + cli.path + " docker "

		assert.Equal(t, "bank-web-1", strings.TrimSpace(docker.run(t, shellhub+ShellHubNamespaceName+"."+device.Name+" ps --format '{{.Names}}'")))

		output, code := docker.try(t, shellhub+ShellHubNamespaceName+"."+device.Name+" exec bank-web-1 sh -c 'echo from the container; exit 5'")
		assert.Equal(t, 5, code)
		assert.Contains(t, output, "from the container")

		docker.run(t, shellhub+ShellHubNamespaceName+"."+device.Name+" --add-context --name bank")
		docker.run(t, "mkdir -p /root/.ssh && cp "+filepath.Join(cli.dir, "home", ".ssh", "config")+" /root/.ssh/config")
		assert.Equal(t, "bank-web-1", docker.run(t, "env -u DOCKER_HOST "+strings.Join(cli.env[:2], " ")+" docker --context bank ps --format '{{.Names}}'"))
	})
}

type webTerminal struct {
	socket *websocket.Conn
	uid    string
}

func openContainerTerminal(t *testing.T, compose *environment.DockerCompose, query string) *webTerminal {
	t.Helper()

	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(compose.BaseURL(), "http")+"/ws/ssh?cols=80&rows=24&"+query, compose.BaseURL())
	require.NoError(t, err)

	socket, err := config.DialContext(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = socket.Close() })

	return &webTerminal{socket: socket}
}

func (w *webTerminal) types(t *testing.T, text string) {
	t.Helper()

	require.NoError(t, websocket.JSON.Send(w.socket, map[string]any{"kind": 1, "data": text}))
}

func (w *webTerminal) awaits(t *testing.T, wanted string) {
	t.Helper()

	var screen strings.Builder

	for !strings.Contains(screen.String(), wanted) {
		var raw []byte
		require.NoError(t, websocket.Message.Receive(w.socket, &raw), screen.String())

		message := struct {
			Kind int `json:"kind"`
			Data any `json:"data"`
		}{}
		if json.Unmarshal(raw, &message) == nil && message.Kind == 5 {
			w.uid, _ = message.Data.(string)

			continue
		}

		screen.Write(raw)
	}
}

func newBrowserSigner(t *testing.T) (signer ssh.Signer, publicKey string) {
	t.Helper()

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err = ssh.NewSignerFromKey(private)
	require.NoError(t, err)

	return signer, string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
}

func signRequest(t *testing.T, signer ssh.Signer, method, target string, at time.Time) string {
	t.Helper()

	sentAt := strconv.FormatInt(at.UnixMilli(), 10)

	nonce := uuid.Generate()

	signature, err := signer.Sign(rand.Reader, []byte("shellhub-request-v1\n"+method+"\n"+target+"\n"+sentAt+"\n"+nonce))
	require.NoError(t, err)

	return ssh.FingerprintSHA256(signer.PublicKey()) + " " + sentAt + " " + nonce + " " + base64.StdEncoding.EncodeToString(signature.Blob)
}

type deviceEngine struct {
	container testcontainers.Container
	volume    string
}

func startDeviceEngine(t *testing.T) deviceEngine {
	t.Helper()

	docker := newDockerClient(t)
	volume := "shellhub-e2e-engine-" + randomHex(t)

	t.Cleanup(func() {
		_, err := docker.VolumeRemove(context.WithoutCancel(t.Context()), volume, client.VolumeRemoveOptions{Force: true})
		assert.NoError(t, err)
	})

	started, err := createAgentContainer(t.Context(), testcontainers.ContainerRequest{
		Image:  engineImage,
		Env:    map[string]string{"DOCKER_TLS_CERTDIR": ""},
		Labels: run.Labels(),
		HostConfigModifier: func(hc *container.HostConfig) {
			hc.Privileged = true
			hc.Mounts = append(hc.Mounts, engineSocket(volume))
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, started.Terminate(context.WithoutCancel(t.Context()))) })
	require.NoError(t, started.Start(t.Context()))

	engine := deviceEngine{container: started, volume: volume}

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		output, code := execShell(t, started, nil, "docker info")
		assert.Zero(tt, code, output)
	}, time.Minute, time.Second)

	return engine
}

func engineSocket(volume string) mount.Mount {
	return mount.Mount{Type: mount.TypeVolume, Source: volume, Target: "/var/run"}
}

func (e deviceEngine) share(req *testcontainers.ContainerRequest) {
	networked := req.HostConfigModifier

	req.HostConfigModifier = func(hc *container.HostConfig) {
		networked(hc)
		hc.Mounts = append(hc.Mounts, engineSocket(e.volume))
	}
}

func (e deviceEngine) run(t *testing.T, command string) string {
	t.Helper()

	output, code := execShell(t, e.container, nil, command)
	require.Zero(t, code, output)

	return output
}

type dockerCLI struct {
	container testcontainers.Container
	address   string
	host      string
}

func startDockerCLI(t *testing.T, compose *environment.DockerCompose, private []byte) *dockerCLI {
	t.Helper()

	file := func(path, content string, mode int64) testcontainers.ContainerFile {
		return testcontainers.ContainerFile{Reader: strings.NewReader(content), ContainerFilePath: path, FileMode: mode}
	}

	started, err := createAgentContainer(t.Context(), testcontainers.ContainerRequest{
		Image:      engineImage,
		Labels:     run.Labels(),
		Entrypoint: []string{"sleep", "infinity"},
		Files: []testcontainers.ContainerFile{
			file("/root/.ssh/id", string(private), 0o600),
			file("/root/.ssh/config", sshClientConfig, 0o600),
			file("/shop.yml", shopCompose, 0o644),
		},
		HostConfigModifier: func(hc *container.HostConfig) { hc.NetworkMode = network.NetworkHost },
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, started.Terminate(context.WithoutCancel(t.Context()), testcontainers.StopTimeout(0)))
	})
	require.NoError(t, started.Start(t.Context()))

	_, port, err := net.SplitHostPort(compose.SSHAddress())
	require.NoError(t, err)

	return &dockerCLI{container: started, address: net.JoinHostPort("127.0.0.1", port)}
}

func (d *dockerCLI) try(t *testing.T, command string) (string, int) {
	t.Helper()

	return execShell(t, d.container, []string{"DOCKER_HOST=ssh://" + d.host + "@" + d.address}, command)
}

func (d *dockerCLI) run(t *testing.T, command string) string {
	t.Helper()

	output, code := d.try(t, command)
	require.Zero(t, code, "%s: %s", command, output)

	return output
}

func execShell(t *testing.T, in testcontainers.Container, env []string, command string) (string, int) {
	t.Helper()

	code, reader, err := in.Exec(t.Context(), []string{"sh", "-c", command}, tcexec.Multiplexed(), tcexec.WithEnv(env))
	require.NoError(t, err)

	output := new(bytes.Buffer)
	_, err = io.Copy(output, reader)
	require.NoError(t, err)

	return strings.TrimSpace(output.String()), code
}

func newDockerIdentity(t *testing.T, compose *environment.DockerCompose) (keyID string, private []byte) {
	t.Helper()

	private = newAgentPrivateKey(t)

	signer, err := ssh.ParsePrivateKey(private)
	require.NoError(t, err)

	key := compose.CreateAPIKey(t, &requests.CreateAPIKey{Name: "docker", ExpiresAt: -1})
	addAPIKeyIdentity(t, compose, "docker", string(ssh.MarshalAuthorizedKey(signer.PublicKey())), nil, false)

	return key.ID, private
}
