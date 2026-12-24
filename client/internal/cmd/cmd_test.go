package cmd

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	acmeTenant = "00000000-0000-4000-0000-00000000acme"
	betaTenant = "00000000-0000-4000-0000-00000000beta"
	hostKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
)

var names = map[string]string{acmeTenant: "acme", betaTenant: "beta"}

type created struct {
	tenant string
	body   map[string]string
}

type fakeServer struct {
	mu sync.Mutex

	tenants []string
	legacy  map[string]bool

	authorizations []url.Values
	challenge      string
	issued         int
	access         string
	refresh        string
	refreshes      int
	grantEnded     bool
	revoked        []string

	refusedTenant  string
	observerIn     string
	renamed        map[string]string
	hostKeys       []string
	tamperMetadata func(*oauth.Metadata)

	raced      bool
	created    []created
	conflict   bool
	devices    map[string][]models.Device
	queries    []url.Values
	sshAddress string
	jumps      []http.Header
	device     *fakeDevice
	jumpDown   bool

	codes            map[string]models.DeviceLoginCodePreview
	accepts          []acceptCall
	replaceAsks      string
	pairedDevice     models.Device
	installScript    string
	installFetches   int
	forbidAccept     bool
	deviceReads      int
	forbidReadsAfter int
}

type acceptCall struct {
	code    string
	uid     string
	tenant  string
	replace bool
}

func (f *fakeServer) serveAccept(t *testing.T, mux *http.ServeMux) {
	t.Helper()

	mux.HandleFunc("GET /install.sh", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.installFetches++
		script := f.installScript
		f.mu.Unlock()

		w.Header().Set("Content-Type", "text/x-shellscript")
		_, _ = io.WriteString(w, script)
	})

	mux.HandleFunc("GET /api/devices/login-code/{code}", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		if r.Header.Get("X-Tenant-ID") == f.refusedTenant {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		preview, ok := f.codes[r.PathValue("code")]
		if ok && preview.Kind == models.DeviceLoginCodeKindDevice && r.Header.Get("X-Tenant-ID") != preview.TenantID {
			ok = false
		}

		if !ok {
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, responses.Error{Message: "device login code not found", Fields: nil})

			return
		}

		writeJSON(w, preview)
	})

	refuseReplacement := func(w http.ResponseWriter, replace bool) bool {
		if f.replaceAsks == "" || replace {
			return false
		}

		w.WriteHeader(http.StatusConflict)
		writeJSON(w, responses.Error{Message: "accepting the device replaces an offline device with the same identity and deletes its record", Fields: map[string]string{"replace": f.replaceAsks}})

		return true
	}

	mux.HandleFunc("POST /api/devices/pairing/{code}/accept", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		var body struct {
			TenantID string `json:"tenant_id"`
			Replace  bool   `json:"replace"`
		}
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}

		assert.Equal(t, body.TenantID, r.Header.Get("X-Tenant-ID"), "a pairing is accepted in the namespace it goes into")

		f.mu.Lock()
		f.accepts = append(f.accepts, acceptCall{code: r.PathValue("code"), uid: "", tenant: body.TenantID, replace: body.Replace})
		f.mu.Unlock()

		if f.forbidAccept {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, responses.Error{Message: "you may not accept devices here", Fields: nil})

			return
		}

		if f.legacy[body.TenantID] {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, responses.Error{Message: "namespace is legacy", Fields: nil})

			return
		}

		if refuseReplacement(w, body.Replace) {
			return
		}

		writeJSON(w, models.DevicePairingAccepted{UID: f.pairedDevice.UID, TenantID: body.TenantID, Namespace: names[body.TenantID], OwnerID: "owner-id"})
	})

	mux.HandleFunc("PATCH /api/devices/{uid}/accept", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		var body struct {
			Replace bool `json:"replace"`
		}
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}

		f.mu.Lock()
		f.accepts = append(f.accepts, acceptCall{code: "", uid: r.PathValue("uid"), tenant: r.Header.Get("X-Tenant-ID"), replace: body.Replace})
		f.mu.Unlock()

		if refuseReplacement(w, body.Replace) {
			return
		}

		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /api/devices/{uid}", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		f.deviceReads++
		if f.forbidAccept || f.forbidReadsAfter > 0 && f.deviceReads > f.forbidReadsAfter {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		if r.PathValue("uid") == f.pairedDevice.UID {
			writeJSON(w, f.pairedDevice)

			return
		}

		for _, device := range f.devices[r.Header.Get("X-Tenant-ID")] {
			if device.UID == r.PathValue("uid") {
				writeJSON(w, device)

				return
			}
		}

		w.WriteHeader(http.StatusNotFound)
	})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value) //nolint:errchkjson // the fixtures this test encodes always encode
}

func accessToken(n int) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"n":%d}`, n)))

	return "header." + payload + ".signature"
}

func (f *fakeServer) issue(w http.ResponseWriter) {
	f.issued++
	f.access = accessToken(f.issued)
	f.refresh = fmt.Sprintf("refresh-%d", f.issued)

	writeJSON(w, map[string]any{
		"access_token": f.access, "refresh_token": f.refresh, "token_type": "Bearer",
		"expires_in": 3600, "scope": "api", "namespaces": f.tenants,
	})
}

func (f *fakeServer) authorized(w http.ResponseWriter, r *http.Request) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.Header.Get("Authorization") != "Bearer "+f.access {
		w.WriteHeader(http.StatusUnauthorized)

		return false
	}

	return true
}

func (f *fakeServer) handler(t *testing.T) http.Handler {
	t.Helper()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		issuer := "http://" + r.Host
		metadata := oauth.Metadata{
			Issuer: issuer, AuthorizationEndpoint: issuer + "/oauth/authorize",
			TokenEndpoint: issuer + "/oauth/token", RevocationEndpoint: issuer + "/oauth/revoke",
		}

		if f.tamperMetadata != nil {
			f.tamperMetadata(&metadata)
		}

		writeJSON(w, metadata)
	})

	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if !assert.NoError(t, r.ParseForm()) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		assert.Equal(t, oauth.ClientID, r.PostForm.Get("client_id"))
		assert.Equal(t, "http://"+r.Host+"/api", r.PostForm.Get("resource"))

		switch r.PostForm.Get("grant_type") {
		case "authorization_code":
			sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if r.PostForm.Get("code") != "the-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
				w.WriteHeader(http.StatusBadRequest)
				writeJSON(w, map[string]string{"error": "invalid_grant"})

				return
			}

			f.grantEnded = false
		case "refresh_token":
			if f.grantEnded || r.PostForm.Get("refresh_token") != f.refresh {
				f.grantEnded = true

				w.WriteHeader(http.StatusBadRequest)
				writeJSON(w, map[string]string{"error": "invalid_grant"})

				return
			}

			f.refreshes++
		}

		f.issue(w)
	})

	mux.HandleFunc("POST /oauth/revoke", func(w http.ResponseWriter, r *http.Request) {
		if !assert.NoError(t, r.ParseForm()) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		f.grantEnded = true
	})

	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		if f.authorized(w, r) {
			keys := f.hostKeys
			if keys == nil && f.device != nil {
				keys = []string{f.device.hostKey()}
			}

			if keys == nil {
				keys = []string{hostKey}
			}

			writeJSON(w, models.Info{Endpoints: models.Endpoints{SSH: f.sshAddress, SSHHostKeys: keys}}) //nolint:exhaustruct // the remaining fields keep their defaults
		}
	})

	mux.HandleFunc("GET /api/namespaces/{tenant}", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		tenant := r.PathValue("tenant")
		assert.Equal(t, tenant, r.Header.Get("X-Tenant-ID"), "a namespace is read in itself")

		if tenant == f.refusedTenant {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		name := names[tenant]
		if renamed, ok := f.renamed[tenant]; ok {
			name = renamed
		}

		writeJSON(w, models.Namespace{Name: name, TenantID: tenant, Settings: &models.NamespaceSettings{Legacy: f.legacy[tenant]}}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("POST /api/ssh-identities", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		var body map[string]string
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		f.created = append(f.created, created{tenant: r.Header.Get("X-Tenant-ID"), body: body})

		if r.Header.Get("X-Tenant-ID") == f.observerIn {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		if f.conflict || f.raced {
			f.raced = false
			w.WriteHeader(http.StatusConflict)

			return
		}

		writeJSON(w, models.SSHIdentity{ID: "identity-id"}) //nolint:exhaustruct // the remaining fields keep their defaults
	})

	mux.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		if !f.authorized(w, r) {
			return
		}

		f.mu.Lock()
		f.queries = append(f.queries, r.URL.Query())
		f.mu.Unlock()

		if r.Header.Get("X-Tenant-ID") == f.refusedTenant {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		devices := f.devices[r.Header.Get("X-Tenant-ID")]
		if devices == nil {
			devices = []models.Device{}
		}

		writeJSON(w, devices)
	})

	f.serveAccept(t, mux)

	mux.HandleFunc("GET /ssh/jump", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.jumps = append(f.jumps, r.Header.Clone())
		f.mu.Unlock()

		if !f.authorized(w, r) {
			return
		}

		f.mu.Lock()
		down := f.jumpDown
		f.mu.Unlock()

		if down {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		upgrader := websocket.Upgrader{Subprotocols: []string{"binary"}} //nolint:exhaustruct // the remaining fields keep their defaults

		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		if f.device != nil {
			f.device.serve(t, wsconnadapter.New(ws))

			return
		}

		_ = ws.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		_ = ws.Close()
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

	return runSplitWith(t, strings.NewReader(""), args...)
}

func runSplitWith(t *testing.T, stdin io.Reader, args ...string) (string, string, error) {
	t.Helper()

	root := NewRootCommand("test")

	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(stdin)
	root.SetArgs(args)

	err := root.ExecuteContext(t.Context())

	return stdout.String() + stderr.String(), stderr.String(), err
}

func serve(t *testing.T, server *fakeServer) string {
	t.Helper()

	if server.sshAddress == "" {
		server.sshAddress = "gateway.example:2222"
	}

	if server.tenants == nil {
		server.tenants = []string{acmeTenant}
	}

	listening := httptest.NewServer(server.handler(t))
	t.Cleanup(listening.Close)

	return listening.URL
}

func browserThatSignsIn(t *testing.T, server *fakeServer) {
	t.Helper()

	browserAnswering(t, server, func(query url.Values, issuer string) string {
		return "code=the-code&state=" + url.QueryEscape(query.Get("state")) + "&iss=" + url.QueryEscape(issuer)
	})
}

func browserThatDeclines(t *testing.T, server *fakeServer) {
	t.Helper()

	browserAnswering(t, server, func(query url.Values, _ string) string {
		return "error=access_denied&state=" + url.QueryEscape(query.Get("state"))
	})
}

func login(t *testing.T, server *fakeServer, args ...string) (string, error) {
	t.Helper()

	browserThatSignsIn(t, server)

	return run(t, append([]string{"login", serve(t, server)}, args...)...)
}

func TestLoginRegistersTheMachineKeyInEveryNamespace(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}} //nolint:exhaustruct // the remaining fields keep their defaults

	out, err := login(t, server)
	require.NoError(t, err)
	assert.Contains(t, out, "in acme, beta")

	require.Len(t, server.authorizations, 1)
	authorization := server.authorizations[0]
	assert.Equal(t, oauth.ClientID, authorization.Get("client_id"))
	assert.Equal(t, "api", authorization.Get("scope"))
	assert.Equal(t, "S256", authorization.Get("code_challenge_method"))
	assert.True(t, strings.HasPrefix(authorization.Get("redirect_uri"), "http://127.0.0.1:"))
	assert.True(t, strings.HasSuffix(authorization.Get("resource"), "/api"))

	installed, err := machinekey.Load()
	require.NoError(t, err)

	hostname, _ := os.Hostname()
	assert.Equal(t, installed.Fingerprint, authorization.Get("machine"), "the grant is this installation's, known by its key")
	assert.Equal(t, hostname, authorization.Get("machine_name"), "the hostname is only the name it shows")

	s, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, accessToken(1), s.AccessToken)
	assert.Equal(t, "refresh-1", s.RefreshToken)
	assert.Equal(t, []string{"acme", "beta"}, s.Names())
	assert.Equal(t, "gateway.example:2222", s.SSH)

	key, err := machinekey.Load()
	require.NoError(t, err)

	require.Len(t, server.created, 2)

	for i, tenant := range []string{acmeTenant, betaTenant} {
		assert.Equal(t, tenant, server.created[i].tenant)
		assert.Equal(t, key.AuthorizedKey(), server.created[i].body["data"])
		assert.Equal(t, "cli", server.created[i].body["source"])
		assert.True(t, strings.HasPrefix(server.created[i].body["name"], "shellhub CLI on "))
	}

	knownHosts, err := session.File(knownHostsName)
	require.NoError(t, err)

	data, err := os.ReadFile(knownHosts) //nolint:gosec // a file this test wrote
	require.NoError(t, err)
	assert.Equal(t, "gateway.example,[gateway.example]:2222,*.shellhub "+hostKey+"\n", string(data))
}

func TestLoginRefusesWhatWouldInjectIntoTheSSHConfig(t *testing.T) {
	for name, server := range map[string]*fakeServer{
		"an endpoint with a newline":     {sshAddress: "gw\nMatch exec \"touch /tmp/owned\":22"},   //nolint:exhaustruct // the remaining fields keep their defaults
		"an endpoint with no port":       {sshAddress: "gateway.example"},                          //nolint:exhaustruct // the remaining fields keep their defaults
		"an endpoint with a named port":  {sshAddress: "gateway.example:ssh"},                      //nolint:exhaustruct // the remaining fields keep their defaults
		"a namespace name with a space":  {renamed: map[string]string{acmeTenant: "acme Match"}},   //nolint:exhaustruct // the remaining fields keep their defaults
		"a namespace name with newlines": {renamed: map[string]string{acmeTenant: "acme\nHost *"}}, //nolint:exhaustruct // the remaining fields keep their defaults
		"a host key with a newline":      {hostKeys: []string{hostKey + "\n* ssh-ed25519 AAAA"}},   //nolint:exhaustruct // the remaining fields keep their defaults
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)

			_, err := login(t, server)
			require.Error(t, err)

			_, err = session.Load()
			require.ErrorIs(t, err, session.ErrNoSession, "nothing the server sent is kept")
		})
	}
}

func TestLoginOpensNothingTheServerPointsOffItsOrigin(t *testing.T) {
	for name, tamper := range map[string]func(m *oauth.Metadata){
		"a file to open":        func(m *oauth.Metadata) { m.AuthorizationEndpoint = "file:///C:/Windows/System32/calc.exe" },
		"a UNC path to open":    func(m *oauth.Metadata) { m.AuthorizationEndpoint = `\\attacker.example\share\run.exe` },
		"tokens sent elsewhere": func(m *oauth.Metadata) { m.TokenEndpoint = "http://attacker.example/oauth/token" },
		"another server's sign-in": func(m *oauth.Metadata) {
			elsewhere := "https://cloud.shellhub.example"
			m.Issuer, m.AuthorizationEndpoint = elsewhere, elsewhere+"/oauth/authorize"
			m.TokenEndpoint, m.RevocationEndpoint = elsewhere+"/oauth/token", elsewhere+"/oauth/revoke"
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)

			server := &fakeServer{tamperMetadata: tamper} //nolint:exhaustruct // the remaining fields keep their defaults
			browserThatDeclines(t, server)

			_, err := run(t, "login", serve(t, server))
			require.Error(t, err)
			assert.Empty(t, server.authorizations, "the browser opens nothing")

			_, err = session.Load()
			require.ErrorIs(t, err, session.ErrNoSession)
		})
	}
}

func openersStarted(t *testing.T) *[][]string {
	t.Helper()

	started := new([][]string)

	previous := startOpener
	t.Cleanup(func() { startOpener = previous })

	startOpener = func(opener *exec.Cmd) error {
		*started = append(*started, opener.Args)

		return nil
	}

	return started
}

func TestTheBrowserOpensOnlyWebAddresses(t *testing.T) {
	started := openersStarted(t)

	for _, raw := range []string{
		"file:///etc/passwd",
		`\\attacker.example\share\run.exe`,
		"ms-settings:",
		"-a Terminal",
		"https://",
		"https://user@shellhub.example/",
		"https://shellhub.example/\x1b[2J",
	} {
		require.ErrorIs(t, openURL(t.Context(), raw), errNotWebAddress, raw)
	}

	assert.Empty(t, *started)

	for _, raw := range []string{
		"https://shellhub.example/oauth/authorize?state=x",
		"http://localhost:8080/oauth/authorize",
	} {
		require.NoError(t, openURL(t.Context(), raw))
	}

	require.Len(t, *started, 2)
	assert.Equal(t, "http://localhost:8080/oauth/authorize", (*started)[1][len((*started)[1])-1], "the address is the opener's last argument")
}

func TestLoginRegistersAKeyAgainWhenAConcurrentLoginRegisteredItFirst(t *testing.T) {
	isolate(t)
	server := &fakeServer{raced: true} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)
	assert.Len(t, server.created, 2, "the second create finds the identity the other login made")
}

func TestLoginRefusesAKeyAnotherMemberHolds(t *testing.T) {
	isolate(t)

	key, err := machinekey.Ensure()
	require.NoError(t, err)

	server := &fakeServer{conflict: true} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err = login(t, server)
	require.ErrorIs(t, err, errKeyTaken)
	assert.Contains(t, err.Error(), "--new-key")

	server.conflict = false

	_, err = login(t, server, "--new-key")
	require.NoError(t, err)

	fresh, err := machinekey.Load()
	require.NoError(t, err)
	assert.NotEqual(t, key.Fingerprint, fresh.Fingerprint)
}

func TestLoginGoesOnPastANamespaceWhereTheRoleTakesNoKey(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, observerIn: betaTenant} //nolint:exhaustruct // the remaining fields keep their defaults

	out, err := login(t, server)
	require.NoError(t, err, "an observer's namespace takes no key, and the login still completes")
	assert.Contains(t, out, "beta")
	assert.Contains(t, out, "cannot add SSH keys")

	s, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"acme", "beta"}, s.Names(), "the namespace stays reachable over the API")
}

func TestLoginRegistersNoKeyInALegacyNamespace(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, legacy: map[string]bool{betaTenant: true}} //nolint:exhaustruct // the remaining fields keep their defaults

	out, err := login(t, server)
	require.NoError(t, err)

	require.Len(t, server.created, 1)
	assert.Equal(t, acmeTenant, server.created[0].tenant)
	assert.Contains(t, out, "beta authorizes SSH by public keys")
}

func TestAnInstallationOnlyInLegacyNamespacesStillHasItsKey(t *testing.T) {
	isolate(t)
	server := &fakeServer{legacy: map[string]bool{acmeTenant: true}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	installed, err := machinekey.Load()
	require.NoError(t, err, "the key identifies the installation even where it is never registered")
	assert.Equal(t, installed.Fingerprint, server.authorizations[0].Get("machine"))
	assert.Empty(t, server.created)
}

func TestANewKeySignsInAsAnotherInstallation(t *testing.T) {
	isolate(t)
	server := new(fakeServer)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = login(t, server, "--new-key")
	require.NoError(t, err)

	require.Len(t, server.authorizations, 2)
	assert.NotEqual(t, server.authorizations[0].Get("machine"), server.authorizations[1].Get("machine"))
}

func TestANewKeyThatNeverSignsInLeavesTheOldKeyInPlace(t *testing.T) {
	isolate(t)
	server := new(fakeServer)

	_, err := login(t, server)
	require.NoError(t, err)

	before, err := machinekey.Load()
	require.NoError(t, err)

	browserAnswering(t, server, func(q url.Values, issuer string) string {
		return "error=access_denied&state=" + url.QueryEscape(q.Get("state")) + "&iss=" + url.QueryEscape(issuer)
	})

	_, err = run(t, "login", serve(t, server), "--new-key")
	require.ErrorIs(t, err, errLoginRefused)

	after, err := machinekey.Load()
	require.NoError(t, err)
	assert.Equal(t, before.Fingerprint, after.Fingerprint, "the session still signs with the key its namespaces know")
}

func TestARefusedTokenIsRefreshedOnceAndTheRequestSentAgain(t *testing.T) {
	isolate(t)
	server := &fakeServer{devices: map[string][]models.Device{acmeTenant: {{Name: "web01"}}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.access = "moved-on"
	server.mu.Unlock()

	out, err := run(t, "ls")
	require.NoError(t, err)
	assert.Contains(t, out, "acme.web01.shellhub")
	assert.Equal(t, 1, server.refreshes)

	s, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, server.access, s.AccessToken, "the new tokens are kept for the next command")
	assert.Equal(t, server.refresh, s.RefreshToken)
}

func TestConcurrentRenewalsSpendOneRefreshToken(t *testing.T) {
	isolate(t)
	server := new(fakeServer)

	_, err := login(t, server)
	require.NoError(t, err)

	stale := accessToken(1)

	var wg sync.WaitGroup

	for range 8 {
		wg.Go(func() {
			s, err := session.Load()
			if !assert.NoError(t, err) {
				return
			}

			assert.NoError(t, s.Renew(t.Context(), stale))
		})
	}

	wg.Wait()

	assert.Equal(t, 1, server.refreshes, "the processes that waited adopted the first one's tokens")
	assert.False(t, server.grantEnded, "no refresh token was spent twice")
}

func TestAnEndedGrantSignsInAgainThroughTheBrowser(t *testing.T) {
	isolate(t)
	server := &fakeServer{devices: map[string][]models.Device{acmeTenant: {{Name: "web01"}}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.access, server.grantEnded = "revoked", true
	server.mu.Unlock()

	out, err := run(t, "ls")
	require.NoError(t, err)
	assert.Contains(t, out, "acme.web01.shellhub")
	assert.Len(t, server.authorizations, 2, "the browser opened again")
	assert.Len(t, server.created, 2, "the new grant registered the machine key again")
}

func TestLogoutRevokesTheSignInAndForgetsIt(t *testing.T) {
	isolate(t)
	server := new(fakeServer)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "logout")
	require.NoError(t, err)

	assert.Equal(t, []string{"refresh-1"}, server.revoked)

	_, err = machinekey.Load()
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = session.Load()
	require.ErrorIs(t, err, session.ErrNoSession)
}

func TestAProcessStartedBeforeLogoutDoesNotSignInAgain(t *testing.T) {
	isolate(t)
	server := new(fakeServer)

	_, err := login(t, server)
	require.NoError(t, err)

	running, err := session.Load()
	require.NoError(t, err)

	_, err = run(t, "logout")
	require.NoError(t, err)

	session.Relogin = relogin
	require.ErrorIs(t, running.Renew(t.Context(), running.AccessToken), session.ErrNoSession)
	assert.Len(t, server.authorizations, 1, "the browser did not open again")
}

func TestARenewalNeverAdoptsASessionForAnotherServer(t *testing.T) {
	isolate(t)
	first, second := new(fakeServer), new(fakeServer)

	_, err := login(t, first)
	require.NoError(t, err)

	running, err := session.Load()
	require.NoError(t, err)

	_, err = login(t, second)
	require.NoError(t, err)

	require.ErrorIs(t, running.Renew(t.Context(), running.AccessToken), session.ErrNoSession,
		"a process talking to the first server must not take up the second one's tokens")
}

func TestListFiltersAndPrintsEveryNamespace(t *testing.T) {
	isolate(t)
	server := &fakeServer{ //nolint:exhaustruct // the remaining fields keep their defaults
		tenants: []string{acmeTenant, betaTenant},
		devices: map[string][]models.Device{
			acmeTenant: { //nolint:exhaustruct // the remaining fields keep their defaults
				{Name: "web01", UID: "uid-1", Online: true, Tags: []models.Tag{{Name: "line-3"}, {Name: "edge"}}}, //nolint:exhaustruct // the remaining fields keep their defaults
				{Name: "web02", UID: "uid-2", Online: true, Tags: []models.Tag{{Name: "line-3"}}},                 //nolint:exhaustruct // the remaining fields keep their defaults
			},
			betaTenant: {{Name: "db01", UID: "uid-3"}}, //nolint:exhaustruct // the remaining fields keep their defaults
		},
	}

	_, err := login(t, server)
	require.NoError(t, err)

	out, err := run(t, "ls", "web", "--online", "--tag", "line-3", "--tag", "edge", "-o", "json")
	require.NoError(t, err)

	query := server.queries[len(server.queries)-1]
	assert.Equal(t, "web", query.Get("filters[name][contains]"))
	assert.Equal(t, "line-3", query.Get("filters[tags.name][eq]"))
	assert.Equal(t, "true", query.Get("filters[online][bool]"))

	var listed []listedDevice
	require.NoError(t, json.Unmarshal([]byte(out), &listed))
	require.Len(t, listed, 1, "the second tag is applied by the client")
	assert.Equal(t, "web01", listed[0].Name)
	assert.Equal(t, "acme", listed[0].Namespace)
	assert.Equal(t, "acme.web01.shellhub", listed[0].Target)

	table, err := run(t, "ls")
	require.NoError(t, err)
	assert.Contains(t, table, "SSH TARGET")
	assert.Contains(t, table, "acme.web02.shellhub")
	assert.Contains(t, table, "beta.db01.shellhub")

	only, err := run(t, "ls", "--namespace", "beta")
	require.NoError(t, err)
	assert.Contains(t, only, "beta.db01.shellhub")
	assert.NotContains(t, only, "acme.")

	_, err = run(t, "ls", "--namespace", "gamma")
	require.ErrorContains(t, err, "acme, beta")
}

func TestListPrintsNoEscapeTheServerSends(t *testing.T) {
	isolate(t)
	server := &fakeServer{ //nolint:exhaustruct // the remaining fields keep their defaults
		devices: map[string][]models.Device{
			acmeTenant: {{Name: "web\x1b]0;owned\x07\n01", UID: "uid-1", Tags: []models.Tag{{Name: "edge\x1b[2J"}}}}, //nolint:exhaustruct // the remaining fields keep their defaults
		},
	}

	_, err := login(t, server)
	require.NoError(t, err)

	table, err := run(t, "ls")
	require.NoError(t, err)
	assert.NotContains(t, table, "\x1b")
	assert.Contains(t, table, "web?]0;owned??01")
	assert.Contains(t, table, "edge?[2J")
}

func TestListShowsTheNamespacesItStillReaches(t *testing.T) {
	isolate(t)
	server := &fakeServer{ //nolint:exhaustruct // the remaining fields keep their defaults
		tenants: []string{acmeTenant, betaTenant},
		devices: map[string][]models.Device{acmeTenant: {{Name: "web01"}}}, //nolint:exhaustruct // the remaining fields keep their defaults
	}

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.refusedTenant = betaTenant
	server.mu.Unlock()

	out, stderr, err := runSplit(t, "ls")
	require.NoError(t, err)
	assert.Contains(t, out, "acme.web01.shellhub", "one namespace out of reach leaves the others listed")
	assert.Contains(t, stderr, "beta")
	assert.Contains(t, stderr, "shellhub login")
}

func TestConfigWritesTheBlockAndIncludesItOnce(t *testing.T) {
	home := isolate(t)

	_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}, legacy: map[string]bool{betaTenant: true}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	key, err := machinekey.Load()
	require.NoError(t, err)

	printed, stderr, err := runSplit(t, "config", "--print")
	require.NoError(t, err)
	assert.Empty(t, stderr, "the block goes to stdout, so it can be redirected to a file")

	lines := strings.Split(printed, "\n")
	require.Len(t, lines, 8, printed)
	assert.Equal(t, "Host *.shellhub", lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "    ProxyCommand ") && strings.HasSuffix(lines[1], " proxy %h"),
		"every device goes through proxy, which picks SSH or HTTPS: %q", lines[1])
	assert.True(t, strings.HasPrefix(lines[2], "    UserKnownHostsFile ") && strings.HasSuffix(lines[2], "known_hosts"), lines[2])
	assert.Equal(t, []string{
		"",
		"Host acme.*.shellhub",
		"    IdentityFile " + filepath.ToSlash(key.Path),
		"    IdentitiesOnly yes",
		"",
	}, lines[3:], "a legacy namespace keeps the person's own keys")

	_, err = os.Stat(filepath.Join(home, ".ssh", "config"))
	require.ErrorIs(t, err, os.ErrNotExist, "--print touches nothing")

	require.NoError(t, os.MkdirAll(filepath.Join(home, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host mine\n    User me\n"), 0o600))

	for range 2 {
		out, err := run(t, "config")
		require.NoError(t, err)
		assert.Contains(t, out, "as in `ssh root@acme.<device>.shellhub`")
	}

	installed, err := os.ReadFile(filepath.Join(home, ".ssh", "config")) //nolint:gosec // a file this test wrote
	require.NoError(t, err)

	included, err := session.File(sshConfigName)
	require.NoError(t, err)

	assert.Equal(t, 1, strings.Count(string(installed), "Include "+included))
	assert.True(t, strings.HasPrefix(string(installed), "Include "), "OpenSSH reads an Include only before the first Host")
	assert.Contains(t, string(installed), "Host mine\n")
}

func TestConfigNamesEveryKeyedNamespaceOnOneHostLine(t *testing.T) {
	isolate(t)

	_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	printed, err := run(t, "config", "--print")
	require.NoError(t, err)
	assert.Contains(t, printed, "\nHost acme.*.shellhub beta.*.shellhub\n    IdentityFile ")
	assert.Equal(t, 1, strings.Count(printed, "IdentityFile "), printed)
}

func TestConfigOffersNoMachineKeyWhenNoneApplies(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		"every namespace is legacy": func(t *testing.T) {
			t.Helper()

			_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}, legacy: map[string]bool{acmeTenant: true, betaTenant: true}}) //nolint:exhaustruct // the remaining fields keep their defaults
			require.NoError(t, err)
		},
		"the machine has no key": func(t *testing.T) {
			t.Helper()

			_, err := login(t, &fakeServer{tenants: []string{acmeTenant}}) //nolint:exhaustruct // the remaining fields keep their defaults
			require.NoError(t, err)
			require.NoError(t, machinekey.Remove())
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			setup(t)

			printed, err := run(t, "config", "--print")
			require.NoError(t, err)
			assert.Equal(t, 1, strings.Count(printed, "Host "), printed)
			assert.NotContains(t, printed, "IdentityFile")
		})
	}
}

func stubSSH(t *testing.T, dir string) string {
	t.Helper()

	recorded := filepath.Join(dir, "args")
	stub := filepath.Join(dir, "ssh")
	require.NoError(t, os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+recorded+"\nexit 3\n"), 0o700)) //nolint:gosec // the stub must be executable

	previous := sshProgram
	sshProgram = stub
	t.Cleanup(func() { sshProgram = previous })

	return recorded
}

func recordedArgs(t *testing.T, recorded string) []string {
	t.Helper()

	data, err := os.ReadFile(recorded) //nolint:gosec // a file this test wrote
	require.NoError(t, err)

	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestSSHRunsTheSystemSSHThroughTheProxy(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "root@web01", "--", "uptime")

	var code ExitStatusError
	require.ErrorAs(t, err, &code)
	assert.Equal(t, ExitStatusError(3), code, "ssh's exit status reaches the shell")

	args := recordedArgs(t, recorded)

	key, err := machinekey.Load()
	require.NoError(t, err)

	assert.Contains(t, args, key.Path)
	assert.Equal(t, []string{"--", "root@acme.web01.shellhub", "uptime"}, args[len(args)-3:], "with one namespace a bare name is enough")

	var proxy string
	for _, arg := range args {
		if strings.HasPrefix(arg, "ProxyCommand=") {
			proxy = arg
		}
	}

	assert.True(t, strings.HasSuffix(proxy, " proxy %h"))
}

func TestSSHNeverReadsTheDestinationAsAnOption(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "-A", "--", "-oProxyCommand=touch@web01", "-v", "uptime")
	require.ErrorAs(t, err, new(ExitStatusError))

	args := recordedArgs(t, recorded)
	assert.Equal(t, []string{"-A", "--", "-oProxyCommand=touch@acme.web01.shellhub", "-v", "uptime"}, args[len(args)-5:],
		"what follows the device behind the person's -- is the command")
}

func TestSSHQuotesAConfigDirectoryWithASpace(t *testing.T) {
	dir := isolate(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "Application Support"))

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "root@web01")
	require.ErrorAs(t, err, new(ExitStatusError))

	knownHosts, err := session.File(knownHostsName)
	require.NoError(t, err)
	assert.Contains(t, recordedArgs(t, recorded), `UserKnownHostsFile="`+filepath.ToSlash(knownHosts)+`"`,
		"ssh splits an option's value at spaces, so the path is quoted")
}

func TestSSHLogsInAsTheLocalNameWithoutItsDomain(t *testing.T) {
	dir := isolate(t)

	previous := currentUser
	currentUser = func() (*osuser.User, error) { return &osuser.User{Username: "john@corp.example.com"}, nil } //nolint:exhaustruct // only the name is read
	t.Cleanup(func() { currentUser = previous })

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "web01")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Contains(t, recordedArgs(t, recorded), "john@acme.web01.shellhub")
}

func TestSSHChoosesTheKeyByTheDestinationsNamespace(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, &fakeServer{tenants: []string{acmeTenant, betaTenant}, legacy: map[string]bool{betaTenant: true}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	recorded := stubSSH(t, dir)

	_, err = run(t, "ssh", "web01")
	require.ErrorContains(t, err, "acme, beta", "with several namespaces the destination names one")

	key, err := machinekey.Load()
	require.NoError(t, err)

	_, err = run(t, "ssh", "root@acme.web01")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Contains(t, recordedArgs(t, recorded), key.Path)

	_, err = run(t, "ssh", "root@beta.db01")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.NotContains(t, recordedArgs(t, recorded), key.Path, "a legacy namespace uses the person's own keys")
	assert.Contains(t, recordedArgs(t, recorded), "root@beta.db01.shellhub")
}

func openStdin(t *testing.T) io.Reader {
	t.Helper()

	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })

	return reader
}

func closedPort(t *testing.T) string {
	t.Helper()

	const first, count = 10000, 20000

	for range 100 {
		offset, err := rand.Int(rand.Reader, big.NewInt(count))
		require.NoError(t, err)

		address := net.JoinHostPort("127.0.0.1", strconv.FormatInt(first+offset.Int64(), 10))

		listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", address)
		if err != nil {
			continue
		}

		require.NoError(t, listener.Close())

		return address
	}

	t.Fatal("no port below the ephemeral range is free")

	return ""
}

func openPort(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	}()

	return listener.Addr().String()
}

func stalledPort(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	var (
		mu   sync.Mutex
		held []net.Conn
	)

	t.Cleanup(func() {
		_ = listener.Close()

		mu.Lock()
		defer mu.Unlock()

		for _, conn := range held {
			_ = conn.Close()
		}
	})

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()

	return listener.Addr().String()
}

func TestProxyGivesUpOnAGatewayThatStallsTheHandshake(t *testing.T) {
	isolate(t)
	server := &fakeServer{sshAddress: stalledPort(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	previous := handshakeTimeout
	handshakeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { handshakeTimeout = previous })

	done := make(chan error, 1)
	go func() {
		_, _, err := runSplitWith(t, openStdin(t), "proxy", "acme.web01.shellhub")
		done <- err
	}()

	select {
	case err := <-done:
		require.Error(t, err, "a handshake that never answers fails instead of hanging")
	case <-time.After(10 * time.Second):
		t.Fatal("proxy still waits on a gateway that never completes the SSH handshake")
	}
}

func TestProxyJumpsOverHTTPSInTheDestinationsNamespace(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, sshAddress: closedPort(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	server.mu.Lock()
	server.access = "moved-on"
	server.mu.Unlock()

	_, _, err = runSplitWith(t, openStdin(t), "proxy", "beta.db01.shellhub")
	require.NoError(t, err)

	require.Len(t, server.jumps, 2, "a refused token is renewed and the jump tried again")
	assert.Equal(t, betaTenant, server.jumps[1].Get("X-Tenant-ID"))
	assert.Equal(t, "Bearer "+server.access, server.jumps[1].Get("Authorization"))
}

func TestProxyFallsBackToHTTPSWhenTheRememberedSSHPortNoLongerAnswers(t *testing.T) {
	isolate(t)
	server := &fakeServer{sshAddress: closedPort(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	stored, err := session.Load()
	require.NoError(t, err)

	stored.Transport = session.TransportSSH
	require.NoError(t, stored.Save())

	_, _, err = runSplitWith(t, openStdin(t), "proxy", "acme.web01.shellhub")
	require.NoError(t, err)
	require.Len(t, server.jumps, 1, "the jump goes over HTTPS once the SSH port refuses the connection")

	stored, err = session.Load()
	require.NoError(t, err)
	assert.Empty(t, stored.Transport, "the next run probes again")
}

func TestProxyReachesALegacyNamespaceOverHTTPSEvenWithTheSSHPortOpen(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, legacy: map[string]bool{betaTenant: true}, sshAddress: openPort(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	_, _, err = runSplitWith(t, openStdin(t), "proxy", "beta.db01.shellhub")
	require.NoError(t, err)

	require.Len(t, server.jumps, 1, "the machine key is not registered in a legacy namespace, so the jump goes by the token")
	assert.Equal(t, betaTenant, server.jumps[0].Get("X-Tenant-ID"))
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

	shut := closedPort(t)

	s := &session.Session{SSH: open, AccessToken: "token"} //nolint:exhaustruct // the remaining fields keep their defaults
	assert.Equal(t, session.TransportSSH, transport(t.Context(), s))

	require.NoError(t, listener.Close())
	assert.Equal(t, session.TransportSSH, transport(t.Context(), s), "the choice that worked is tried first next time")

	blocked := &session.Session{SSH: shut, AccessToken: "token"} //nolint:exhaustruct // the remaining fields keep their defaults
	assert.Equal(t, session.TransportHTTPS, transport(t.Context(), blocked))
}

func TestRememberingTheTransportKeepsTokensAnotherProcessRotated(t *testing.T) {
	isolate(t)
	server := &fakeServer{sshAddress: closedPort(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	running, err := session.Load()
	require.NoError(t, err)

	rotated, err := session.Load()
	require.NoError(t, err)

	rotated.AccessToken, rotated.RefreshToken = "rotated-access", "rotated-refresh"
	require.NoError(t, rotated.Save())

	assert.Equal(t, session.TransportHTTPS, transport(t.Context(), running))

	stored, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, "rotated-refresh", stored.RefreshToken, "a spent refresh token is never written back")
	assert.Equal(t, session.TransportHTTPS, stored.Transport, "the choice is remembered")
}

func TestALoginRefusedInANamespaceSaysSo(t *testing.T) {
	isolate(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, refusedTenant: betaTenant} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.ErrorIs(t, err, client.ErrUnauthorized, "the refusal comes back instead of a wait on the session's own lock")
}

func answered(location chan<- string, value string) {
	select {
	case location <- value:
	default:
	}
}

func browserAnswering(t *testing.T, server *fakeServer, answer func(query url.Values, issuer string) string, strays ...func(issuer string) string) <-chan string {
	t.Helper()

	location := make(chan string, 1)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }} //nolint:exhaustruct // only redirects are read

	previous := openBrowser
	t.Cleanup(func() { openBrowser = previous })

	openBrowser = func(ctx context.Context, raw string) error {
		opened, err := url.Parse(raw)
		require.NoError(t, err)

		query := opened.Query()

		server.mu.Lock()
		server.authorizations = append(server.authorizations, query)
		server.challenge = query.Get("code_challenge")
		server.mu.Unlock()

		go func() {
			issuer := opened.Scheme + "://" + opened.Host

			for _, stray := range strays {
				request, _ := http.NewRequestWithContext(ctx, http.MethodGet, query.Get("redirect_uri")+"?"+stray(issuer), nil)

				response, err := noFollow.Do(request)
				if err != nil {
					answered(location, "the stray callback failed: "+err.Error())

					continue
				}

				_ = response.Body.Close()

				if response.StatusCode != http.StatusBadRequest || response.Header.Get("Location") != "" {
					answered(location, "the stray callback was answered "+response.Status+" "+response.Header.Get("Location"))
				}
			}

			callback := query.Get("redirect_uri") + "?" + answer(query, issuer)

			request, _ := http.NewRequestWithContext(ctx, http.MethodGet, callback, nil)

			response, err := noFollow.Do(request)
			if err != nil {
				answered(location, err.Error())

				return
			}

			_ = response.Body.Close()
			answered(location, response.Header.Get("Location"))
		}()

		return nil
	}

	return location
}

func TestTheCallbackSendsTheBrowserBackToTheServer(t *testing.T) {
	for name, tc := range map[string]struct {
		answer  func(query url.Values, issuer string) string
		strays  []func(issuer string) string
		refused string
		err     error
	}{
		"the login the command started": {
			answer: func(q url.Values, issuer string) string {
				return "code=the-code&state=" + url.QueryEscape(q.Get("state")) + "&iss=" + url.QueryEscape(issuer)
			},
		},
		"the login the command started, after a callback that does not know its state": {
			strays: []func(issuer string) string{
				func(issuer string) string { return "code=another-code&state=another&iss=" + url.QueryEscape(issuer) },
			},
			answer: func(q url.Values, issuer string) string {
				return "code=the-code&state=" + url.QueryEscape(q.Get("state")) + "&iss=" + url.QueryEscape(issuer)
			},
		},
		"another server": {
			answer: func(q url.Values, _ string) string {
				return "code=the-code&state=" + url.QueryEscape(q.Get("state")) + "&iss=https://evil.example"
			},
			refused: "?refused=1", err: errLoginIssuer,
		},
		"a refusal": {
			answer: func(q url.Values, issuer string) string {
				return "error=access_denied&state=" + url.QueryEscape(q.Get("state")) + "&iss=" + url.QueryEscape(issuer)
			},
			refused: "?declined=1", err: errLoginRefused,
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			server := new(fakeServer)
			address := serve(t, server)
			location := browserAnswering(t, server, tc.answer, tc.strays...)

			_, err := run(t, "login", address)

			landing := address + "/cli/done"
			if tc.refused != "" {
				require.ErrorIs(t, err, tc.err)
				assert.Equal(t, landing+tc.refused, <-location)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, landing, <-location)
		})
	}
}
