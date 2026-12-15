package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testTenant = "tenant-id"
	testUserID = "user-id"
	hostKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
)

type fakeAPI struct {
	mu         sync.Mutex
	challenge  string
	identities []models.SSHIdentity
	created    []map[string]string
	deleted    []string
	conflict   bool
	devices    []models.Device
	queries    []url.Values
	legacy     bool
	sshAddress string
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value) //nolint:errchkjson // the fixtures this test encodes always encode
}

func (f *fakeAPI) handler(t *testing.T) http.Handler {
	t.Helper()

	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/cli/login/token", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}

		sum := sha256.Sum256([]byte(body["verifier"]))
		if body["code"] != "the-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		tenant := testTenant
		writeJSON(w, models.UserAuthResponse{Token: "token", Tenant: &tenant, User: "gustavo", ID: testUserID}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, models.Info{Endpoints: models.Endpoints{SSH: f.sshAddress, SSHHostKeys: []string{hostKey}}}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("GET /api/namespaces/{tenant}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, models.Namespace{Name: "acme", TenantID: testTenant, Settings: &models.NamespaceSettings{Legacy: f.legacy}}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("POST /api/ssh-identities", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		f.created = append(f.created, body)

		if f.conflict {
			w.WriteHeader(http.StatusConflict)

			return
		}

		writeJSON(w, models.SSHIdentity{ID: "identity-id"}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("GET /api/ssh-identities", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, f.identities)
	})

	mux.HandleFunc("DELETE /api/ssh-identities/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.deleted = append(f.deleted, r.PathValue("id"))
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.queries = append(f.queries, r.URL.Query())
		f.mu.Unlock()

		writeJSON(w, f.devices)
	})

	return mux
}

func isolate(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", dir)

	return dir
}

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	out, _, err := runSplit(t, args...)

	return out, err
}

func runSplit(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	root := NewRootCommand("test")

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	err := root.ExecuteContext(t.Context())

	return stdout.String() + stderr.String(), stderr.String(), err
}

func serve(t *testing.T, api *fakeAPI) string {
	t.Helper()

	if api.sshAddress == "" {
		api.sshAddress = "gateway.example:2222"
	}

	server := httptest.NewServer(api.handler(t))
	t.Cleanup(server.Close)

	return server.URL
}

func browserThatSignsIn(t *testing.T, api *fakeAPI) {
	t.Helper()

	previous := openBrowser
	t.Cleanup(func() { openBrowser = previous })

	openBrowser = func(ctx context.Context, raw string) error {
		opened, err := url.Parse(raw)
		require.NoError(t, err)

		query := opened.Query()
		api.challenge = query.Get("challenge")

		go func() {
			callback := "http://127.0.0.1:" + query.Get("port") + "/callback?code=the-code&state=" + url.QueryEscape(query.Get("state"))

			request, _ := http.NewRequestWithContext(ctx, http.MethodGet, callback, nil)
			if response, err := http.DefaultClient.Do(request); err == nil {
				_ = response.Body.Close()
			}
		}()

		return nil
	}
}

func login(t *testing.T, api *fakeAPI, args ...string) (string, error) {
	t.Helper()

	browserThatSignsIn(t, api)

	return run(t, append([]string{"login", serve(t, api)}, args...)...)
}

func TestLoginRegistersTheMachineKey(t *testing.T) {
	isolate(t)
	api := new(fakeAPI)

	out, err := login(t, api)
	require.NoError(t, err)
	assert.Contains(t, out, "Logged in as gustavo in namespace acme")

	s, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, "token", s.Token)
	assert.Equal(t, "acme", s.Namespace)
	assert.Equal(t, "gateway.example:2222", s.SSH)

	key, err := machinekey.Load()
	require.NoError(t, err)

	require.Len(t, api.created, 1)
	assert.Equal(t, key.AuthorizedKey(), api.created[0]["data"])
	assert.Equal(t, "cli", api.created[0]["source"])
	assert.True(t, strings.HasPrefix(api.created[0]["name"], "shellhub CLI on "))

	knownHosts, err := session.File(knownHostsName)
	require.NoError(t, err)

	data, err := os.ReadFile(knownHosts) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "gateway.example,[gateway.example]:2222,*.shellhub "+hostKey+"\n", string(data))
}

func TestLoginKeepsAKeyTheUserAlreadyRegistered(t *testing.T) {
	isolate(t)

	key, err := machinekey.Ensure()
	require.NoError(t, err)

	api := &fakeAPI{conflict: true, identities: []models.SSHIdentity{{ID: "mine", Fingerprint: key.Fingerprint, PrincipalID: testUserID}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err = login(t, api)
	require.NoError(t, err)
}

func TestLoginRefusesAKeyAnotherMemberHolds(t *testing.T) {
	isolate(t)

	key, err := machinekey.Ensure()
	require.NoError(t, err)

	api := &fakeAPI{conflict: true, identities: []models.SSHIdentity{{ID: "theirs", Fingerprint: key.Fingerprint, PrincipalID: "someone-else"}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err = login(t, api)
	require.ErrorIs(t, err, errKeyTaken)
	assert.Contains(t, err.Error(), "--new-key")

	api.conflict = false

	_, err = login(t, api, "--new-key")
	require.NoError(t, err)

	fresh, err := machinekey.Load()
	require.NoError(t, err)
	assert.NotEqual(t, key.Fingerprint, fresh.Fingerprint)
}

func TestLoginInALegacyNamespaceRegistersNothing(t *testing.T) {
	isolate(t)
	api := &fakeAPI{legacy: true} //nolint:exhaustruct // the remaining fields keep their defaults

	out, err := login(t, api)
	require.NoError(t, err)

	assert.Empty(t, api.created)
	assert.Contains(t, out, "public keys")
}

func TestLogoutRemovesTheIdentityTheKeyAndTheSession(t *testing.T) {
	isolate(t)
	api := new(fakeAPI)

	_, err := login(t, api)
	require.NoError(t, err)

	key, err := machinekey.Load()
	require.NoError(t, err)

	api.identities = []models.SSHIdentity{
		{ID: "mine", Fingerprint: key.Fingerprint, PrincipalID: testUserID},               //nolint:exhaustruct // the remaining fields keep their defaults
		{ID: "theirs", Fingerprint: "SHA256:something-else", PrincipalID: "someone-else"}, //nolint:exhaustruct // the remaining fields keep their defaults
	}

	_, err = run(t, "logout")
	require.NoError(t, err)

	assert.Equal(t, []string{"mine"}, api.deleted)

	_, err = machinekey.Load()
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = session.Load()
	require.ErrorIs(t, err, session.ErrNoSession)
}

func TestListFiltersAndPrints(t *testing.T) {
	isolate(t)
	api := &fakeAPI{devices: []models.Device{ //nolint:exhaustruct // the remaining fields keep their defaults
		{Name: "web01", UID: "uid-1", Online: true, Tags: []models.Tag{{Name: "line-3"}, {Name: "edge"}}}, //nolint:exhaustruct // the remaining fields keep their defaults
		{Name: "web02", UID: "uid-2", Online: true, Tags: []models.Tag{{Name: "line-3"}}},                 //nolint:exhaustruct // the remaining fields keep their defaults
	}}

	_, err := login(t, api)
	require.NoError(t, err)

	out, err := run(t, "ls", "web", "--online", "--tag", "line-3", "--tag", "edge", "-o", "json")
	require.NoError(t, err)

	query := api.queries[len(api.queries)-1]
	assert.Equal(t, "web", query.Get("filters[name][contains]"))
	assert.Equal(t, "line-3", query.Get("filters[tags.name][eq]"))
	assert.Equal(t, "true", query.Get("filters[online][bool]"))

	var listed []listedDevice
	require.NoError(t, json.Unmarshal([]byte(out), &listed))
	require.Len(t, listed, 1, "the second tag is applied by the client")
	assert.Equal(t, "web01", listed[0].Name)
	assert.Equal(t, "acme.web01.shellhub", listed[0].Target)

	table, err := run(t, "ls")
	require.NoError(t, err)
	assert.Contains(t, table, "SSH TARGET")
	assert.Contains(t, table, "acme.web02.shellhub")
}

func TestConfigWritesTheBlockAndIncludesItOnce(t *testing.T) {
	home := isolate(t)

	_, err := login(t, new(fakeAPI))
	require.NoError(t, err)

	printed, stderr, err := runSplit(t, "config", "--print")
	require.NoError(t, err)
	assert.Empty(t, stderr, "the block goes to stdout, so it can be redirected to a file")
	assert.Contains(t, printed, "Host *.shellhub\n    ProxyJump gateway.example:2222\n")
	assert.NotContains(t, printed, "HostKeyAlias")
	assert.Contains(t, printed, "Host gateway.example\n    Port 2222\n")

	_, err = os.Stat(filepath.Join(home, ".ssh", "config"))
	require.ErrorIs(t, err, os.ErrNotExist, "--print touches nothing")

	https, err := run(t, "config", "--print", "--https")
	require.NoError(t, err)
	assert.Contains(t, https, " proxy %h\n")
	assert.NotContains(t, https, "ProxyJump")

	require.NoError(t, os.MkdirAll(filepath.Join(home, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host mine\n    User me\n"), 0o600))

	for range 2 {
		out, err := run(t, "config")
		require.NoError(t, err)
		assert.Contains(t, out, "answer as acme.<device>.shellhub, as in `ssh root@acme.<device>.shellhub`")
	}

	installed, err := os.ReadFile(filepath.Join(home, ".ssh", "config")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)

	included, err := session.File(sshConfigName)
	require.NoError(t, err)

	assert.Equal(t, 1, strings.Count(string(installed), "Include "+included))
	assert.True(t, strings.HasPrefix(string(installed), "Include "), "OpenSSH reads an Include only before the first Host")
	assert.Contains(t, string(installed), "Host mine\n")
}

func TestSSHRunsTheSystemSSHThroughTheProxy(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeAPI))
	require.NoError(t, err)

	recorded := filepath.Join(dir, "args")
	stub := filepath.Join(dir, "ssh")
	require.NoError(t, os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+recorded+"\nexit 3\n"), 0o700)) //nolint:gosec // the stub must be executable

	previous := sshProgram
	sshProgram = stub
	t.Cleanup(func() { sshProgram = previous })

	_, err = run(t, "ssh", "root@web01", "--", "uptime")

	var code ExitStatusError
	require.ErrorAs(t, err, &code)
	assert.Equal(t, ExitStatusError(3), code, "ssh's exit status reaches the shell")

	data, err := os.ReadFile(recorded) //nolint:gosec // a file this test wrote
	require.NoError(t, err)

	args := strings.Split(strings.TrimSpace(string(data)), "\n")

	key, err := machinekey.Load()
	require.NoError(t, err)

	assert.Contains(t, args, key.Path)
	assert.Equal(t, []string{"root@acme.web01.shellhub", "uptime"}, args[len(args)-2:])

	var proxy string
	for _, arg := range args {
		if strings.HasPrefix(arg, "ProxyCommand=") {
			proxy = arg
		}
	}

	assert.True(t, strings.HasSuffix(proxy, " proxy %h"))
}

func TestTransportPrefersTheSSHPortAndRemembersTheChoice(t *testing.T) {
	isolate(t)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	open := listener.Addr().String()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	}()

	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	shut := closed.Addr().String()
	require.NoError(t, closed.Close())

	s := &session.Session{SSH: open, Token: "token"} //nolint:exhaustruct // the remaining fields keep their defaults
	assert.Equal(t, session.TransportSSH, transport(t.Context(), s))

	require.NoError(t, listener.Close())
	assert.Equal(t, session.TransportSSH, transport(t.Context(), s), "the choice that worked is tried first next time")

	blocked := &session.Session{SSH: shut, Token: "token"} //nolint:exhaustruct // the remaining fields keep their defaults
	assert.Equal(t, session.TransportHTTPS, transport(t.Context(), blocked))
}

func TestTheCallbackSendsTheBrowserBackToTheConsole(t *testing.T) {
	const landing = "https://shellhub.example/cli/done?step=login"

	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }} //nolint:exhaustruct // only redirects are read

	for name, tc := range map[string]struct {
		state    string
		location string
		err      error
	}{
		"the login the command started": {state: "the-state", location: landing},
		"another login":                 {state: "another", location: landing + "&refused=1", err: errLoginState},
	} {
		t.Run(name, func(t *testing.T) {
			listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
			require.NoError(t, err)

			location := make(chan string, 1)

			go func() {
				request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String()+"/callback?code=the-code&state="+tc.state, nil)

				response, err := noFollow.Do(request)
				if err != nil {
					location <- err.Error()

					return
				}

				_ = response.Body.Close()
				location <- response.Header.Get("Location")
			}()

			code, err := waitForCode(t.Context(), listener, "the-state", landing)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "the-code", code)
			}

			assert.Equal(t, tc.location, <-location)
		})
	}
}
