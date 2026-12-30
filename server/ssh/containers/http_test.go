package containers

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/pkg/validator"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	"github.com/shellhub-io/shellhub/server/ssh/exec"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/shellhub-io/shellhub/server/ssh/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type refusingOpener struct {
	err   error
	asked []exec.OpenRequest
}

func (c *refusingOpener) Connect(_ context.Context, req exec.OpenRequest) (*gossh.Client, error) {
	c.asked = append(c.asked, req)

	return nil, c.err
}

type fakeService struct {
	identities map[string]*models.SSHIdentity
	touched    []string
	policies   []models.ContainerPolicy
	hosts      []models.ContainerHost
	containers []models.Container
	on         []string
	asking     []models.Principal
	listed     *requests.ContainerList
}

func (s *fakeService) GetDevice(_ context.Context, _ scope.Scope, uid models.UID) (*models.Device, error) {
	return &models.Device{UID: string(uid), Name: "server-1"}, nil
}

func (s *fakeService) ContainerPoliciesFor(context.Context, scope.Scope, models.Principal, models.UID, string) ([]models.ContainerPolicy, error) {
	return s.policies, nil
}

func (s *fakeService) ContainerHosts(_ context.Context, _ scope.Scope, principal models.Principal, _ string) ([]models.ContainerHost, error) {
	s.asking = append(s.asking, principal)

	return s.hosts, nil
}

func (s *fakeService) ListContainers(_ context.Context, _ scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error) {
	s.on, s.listed = devices, req

	return s.containers, int64(len(s.containers)) + 40, nil
}

func (s *fakeService) ResolveSSHIdentity(_ context.Context, tenant, fingerprint string) (*models.SSHIdentity, bool, error) {
	identity, found := s.identities[tenant+" "+fingerprint]

	return identity, found, nil
}

func (s *fakeService) TouchSSHIdentity(_ context.Context, _, fingerprint string) error {
	s.touched = append(s.touched, fingerprint)

	return nil
}

var testNow = time.Unix(1_700_000_000, 0)

type browserKey struct {
	private  ed25519.PrivateKey
	identity *models.SSHIdentity
}

func newBrowserKey(t *testing.T, person string) browserKey {
	t.Helper()

	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	key, err := gossh.NewPublicKey(public)
	require.NoError(t, err)

	return browserKey{private: private, identity: &models.SSHIdentity{
		PrincipalID: person, PrincipalType: models.PrincipalUser,
		Fingerprint: gossh.FingerprintSHA256(key), Data: gossh.MarshalAuthorizedKey(key),
	}}
}

func (k browserKey) sign(method, target string, at time.Time) string {
	sentAt := strconv.FormatInt(at.UnixMilli(), 10)
	nonce := uuid.Generate()
	signature := ed25519.Sign(k.private, SignedText(method, target, sentAt, nonce))

	return k.identity.Fingerprint + " " + sentAt + " " + nonce + " " + base64.StdEncoding.EncodeToString(signature)
}

func (k browserKey) enrolledIn(tenant string) *fakeService {
	return &fakeService{
		identities: map[string]*models.SSHIdentity{tenant + " " + k.identity.Fingerprint: k.identity},
		policies:   []models.ContainerPolicy{{}},
	}
}

type echoValidator struct{ *validator.Validator }

func (v echoValidator) Validate(s any) error {
	if err := v.Struct(s); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid")
	}

	return nil
}

func ask(t *testing.T, opener SessionOpener, caller identity.Identity, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	return askIn(t, t.Context(), opener, caller, method, target)
}

func askIn(t *testing.T, ctx context.Context, opener SessionOpener, caller identity.Identity, method, target string) *httptest.ResponseRecorder {
	t.Helper()

	key := newBrowserKey(t, caller.ID)

	return send(ctx, newRouter(opener, key.enrolledIn(caller.TenantID)), caller, method, target, key.sign(method, target, testNow))
}

func newRouter(opener SessionOpener, service Service) *echo.Echo {
	return newRouterAt(clock.NewFixed(testNow), opener, service)
}

func newRouterAt(now clock.Timers, opener SessionOpener, service Service) *echo.Echo {
	router := echo.New()
	router.Validator = echoValidator{validator.New()}
	router.HTTPErrorHandler = handlers.NewErrors(nil)

	handler := NewHandler(opener, service, now, web.NewOffers())
	router.GET(ListPath, handler.List)
	router.GET(HostsPath, handler.Hosts)
	router.POST(StopPath, handler.act("stop"))
	router.POST(TerminalPath, handler.Terminal)
	router.GET(LogsPath, handler.Logs)

	return router
}

func send(ctx context.Context, router http.Handler, caller identity.Identity, method, target, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(identity.NewContext(ctx, caller), method, target, http.NoBody)
	if signature != "" {
		req.Header.Set(SignatureHeader, signature)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	return rec
}

func TestARequestNeedsTheSignatureOfAnEnrolledKeyOfTheCaller(t *testing.T) {
	const target = "/devices/d1/containers/ab/terminal?x=1"

	ana := identity.Identity{ID: "ana", TenantID: "tenant"}
	past := testNow.Add(-time.Hour)

	key := newBrowserKey(t, "ana")
	stranger := newBrowserKey(t, "ana")
	good := key.sign(http.MethodPost, target, testNow)

	expired := *key.identity
	expired.ExpiresAt = &past

	once := *key.identity
	once.SingleUse = true

	automation := *key.identity
	automation.PrincipalType = models.PrincipalAPIKey

	bruno := *key.identity
	bruno.PrincipalID = "bruno"

	for name, tc := range map[string]struct {
		enrolled  *models.SSHIdentity
		tenant    string
		signature string
		code      int
		message   string
	}{
		"signed":                       {key.identity, "tenant", good, http.StatusOK, "token"},
		"signed a little ago":          {key.identity, "tenant", key.sign(http.MethodPost, target, testNow.Add(-4*time.Minute)), http.StatusOK, "token"},
		"not signed":                   {key.identity, "tenant", "", http.StatusPreconditionRequired, "register this browser"},
		"a key nobody enrolled":        {key.identity, "tenant", stranger.sign(http.MethodPost, target, testNow), http.StatusPreconditionRequired, "register this browser"},
		"enrolled in another tenant":   {key.identity, "other", good, http.StatusPreconditionRequired, "register this browser"},
		"another person's key":         {&bruno, "tenant", good, http.StatusPreconditionRequired, "register this browser"},
		"an API key's key":             {&automation, "tenant", good, http.StatusPreconditionRequired, "register this browser"},
		"a key for one use":            {&once, "tenant", good, http.StatusPreconditionRequired, "register this browser"},
		"an expired key":               {&expired, "tenant", good, http.StatusForbidden, "SSH key expired"},
		"signed for another path":      {key.identity, "tenant", key.sign(http.MethodPost, "/devices/d1/containers/cd/terminal?x=1", testNow), http.StatusForbidden, "not valid"},
		"signed for another query":     {key.identity, "tenant", key.sign(http.MethodPost, "/devices/d1/containers/ab/terminal?x=2", testNow), http.StatusForbidden, "not valid"},
		"signed for another method":    {key.identity, "tenant", key.sign(http.MethodGet, target, testNow), http.StatusForbidden, "not valid"},
		"signed too long ago":          {key.identity, "tenant", key.sign(http.MethodPost, target, testNow.Add(-6*time.Minute)), http.StatusForbidden, "clock"},
		"signed too far ahead":         {key.identity, "tenant", key.sign(http.MethodPost, target, testNow.Add(6*time.Minute)), http.StatusForbidden, "clock"},
		"a signature that is cut":      {key.identity, "tenant", good[:len(good)-8], http.StatusForbidden, "not valid"},
		"something else in the header": {key.identity, "tenant", "nonsense", http.StatusForbidden, "not valid"},
	} {
		t.Run(name, func(t *testing.T) {
			service := &fakeService{
				identities: map[string]*models.SSHIdentity{tc.tenant + " " + tc.enrolled.Fingerprint: tc.enrolled},
				policies:   []models.ContainerPolicy{{}},
			}

			rec := send(t.Context(), newRouter(&refusingOpener{}, service), ana, http.MethodPost, target, tc.signature)
			assert.Equal(t, tc.code, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.message)

			if tc.code == http.StatusOK {
				assert.Equal(t, []string{key.identity.Fingerprint}, service.touched)
			} else {
				assert.Empty(t, service.touched)
			}
		})
	}
}

func TestASignatureWorksOnce(t *testing.T) {
	const target = "/devices/d1/containers/ab/terminal?x=1"

	ana := identity.Identity{ID: "ana", TenantID: "tenant"}
	key := newBrowserKey(t, "ana")
	router := newRouter(&refusingOpener{}, key.enrolledIn("tenant"))
	signature := key.sign(http.MethodPost, target, testNow)

	assert.Equal(t, http.StatusOK, send(t.Context(), router, ana, http.MethodPost, target, signature).Code)
	assert.Equal(t, http.StatusForbidden, send(t.Context(), router, ana, http.MethodPost, target, signature).Code)
	assert.Equal(t, http.StatusOK, send(t.Context(), router, ana, http.MethodPost, target, key.sign(http.MethodPost, target, testNow)).Code)
}

func TestASessionIsOpenedAsTheCallerForContainers(t *testing.T) {
	opener := &refusingOpener{err: exec.ErrNoPolicy}
	caller := identity.Identity{ID: "ana", TenantID: "tenant", Role: authorizer.RoleOperator}

	rec := ask(t, opener, caller, http.MethodPost, "/devices/d1/containers/ab/stop")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "no container policy lets you use the containers")

	require.Len(t, opener.asked, 1)
	assert.Equal(t, "d1", opener.asked[0].Device)
	assert.Equal(t, tunnelproto.DockerUser, opener.asked[0].Username)
	assert.Equal(t, webhandoff.Exec{Principal: models.Principal{Kind: models.PrincipalUser, ID: "ana"}}, opener.asked[0].Exec)
}

func TestWhatIsRefusedBeforeASessionOpens(t *testing.T) {
	person := identity.Identity{ID: "ana", TenantID: "tenant"}

	for name, tc := range map[string]struct {
		caller         identity.Identity
		method, target string
		code           int
	}{
		"a path for an ID":        {person, http.MethodPost, "/devices/d1/containers/web%2F..%2Fx/stop", http.StatusBadRequest},
		"a tail that is too long": {person, http.MethodGet, "/devices/d1/containers/ab/logs?tail=5001", http.StatusBadRequest},
		"no person":               {identity.Identity{TenantID: "tenant"}, http.MethodPost, "/devices/d1/containers/ab/stop", http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			opener := &refusingOpener{err: exec.ErrUnreachable}

			assert.Equal(t, tc.code, ask(t, opener, tc.caller, tc.method, tc.target).Code)
			assert.Empty(t, opener.asked)
		})
	}
}

func TestLogsLoseTheEngineFraming(t *testing.T) {
	frame := func(stream byte, text string) []byte {
		framed := []byte{stream, 0, 0, 0}
		framed = binary.BigEndian.AppendUint32(framed, uint32(len(text))) //nolint:gosec // a few bytes

		return append(framed, text...)
	}

	framed := bytes.Join([][]byte{frame(1, "one\n"), frame(2, ""), frame(2, "two\n"), frame(1, "three")}, nil)

	for name, source := range map[string]io.Reader{
		"whole":        bytes.NewReader(framed),
		"byte by byte": iotest.OneByteReader(bytes.NewReader(framed)),
	} {
		text, err := io.ReadAll(&unframed{source: io.NopCloser(source)})
		require.NoError(t, err, name)
		assert.Equal(t, "one\ntwo\nthree", string(text), name)
	}
}

type shellStream struct {
	io.Reader
	typed  bytes.Buffer
	closed chan struct{}
	once   sync.Once
}

func (s *shellStream) Write(p []byte) (int, error) { return s.typed.Write(p) }

func (s *shellStream) Close() error {
	s.once.Do(func() { close(s.closed) })

	return nil
}

func TestAShellNobodyReadsStillLetsGoOfTheDevice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stream := &shellStream{closed: make(chan struct{})}
		released := make(chan struct{})

		opened := newContainerShell(&terminal{stream: stream}, func() { close(released) })
		require.NoError(t, opened.Close())

		<-released
		<-stream.closed
	})
}

func TestAShellTakesTheLatestSizeAndLetsGoOfTheDeviceOnce(t *testing.T) {
	output, shell := io.Pipe()
	stream := &shellStream{Reader: output, closed: make(chan struct{})}
	sizes, taken := make(chan web.Dimensions), make(chan struct{}, 1)
	released := 0

	opened := newContainerShell(&terminal{stream: stream, resize: func(to web.Dimensions) error {
		taken <- struct{}{}

		sizes <- to

		return nil
	}}, func() { released++ })

	require.NoError(t, opened.WindowChange(24, 80))
	<-taken

	for _, cols := range []int{90, 100, 0, maxSide + 1} {
		require.NoError(t, opened.WindowChange(30, cols))
	}

	assert.Equal(t, web.Dimensions{Cols: 80, Rows: 24}, <-sizes)
	<-taken
	assert.Equal(t, web.Dimensions{Cols: 100, Rows: 30}, <-sizes, "one replaced before it left is never sent, and one no terminal has is ignored")

	require.NoError(t, shell.Close())

	for range 2 {
		_, err := opened.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
	}

	assert.Equal(t, 1, released)
}

func TestTheReasonReachesThePerson(t *testing.T) {
	person := identity.Identity{ID: "ana", TenantID: "tenant"}

	for err, wanted := range map[error]struct {
		code    int
		message string
	}{
		exec.ErrUnreachable:   {http.StatusConflict, "the device cannot be reached"},
		exec.ErrDeviceRefused: {http.StatusConflict, "update its agent"},
	} {
		rec := ask(t, &refusingOpener{err: err}, person, http.MethodPost, "/devices/d1/containers/ab/stop")
		assert.Equal(t, wanted.code, rec.Code)
		assert.Contains(t, rec.Body.String(), wanted.message)
	}
}

func TestAnAdministratorSignedInAsSomeoneElseIsRefused(t *testing.T) {
	impersonated := &refusingOpener{err: exec.ErrNoPolicy}
	rec := askIn(t, authctx.WithUserBearer(t.Context(), "ana", 1, true, 0, "s"), impersonated, identity.Identity{ID: "ana", TenantID: "tenant"}, http.MethodPost, "/devices/d1/containers/ab/stop")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Empty(t, impersonated.asked)
}

type slowOpener struct{ connecting, giveUp chan struct{} }

func (c slowOpener) Connect(context.Context, exec.OpenRequest) (*gossh.Client, error) {
	c.connecting <- struct{}{}
	<-c.giveUp

	return nil, exec.ErrUnreachable
}

func TestAPersonHoldsSoManySessions(t *testing.T) {
	const target = "/devices/d1/containers/ab/stop"

	keys := map[string]browserKey{"ana": newBrowserKey(t, "ana"), "bruno": newBrowserKey(t, "bruno")}
	service := &fakeService{identities: map[string]*models.SSHIdentity{}, policies: []models.ContainerPolicy{{}}}

	for _, key := range keys {
		service.identities["tenant "+key.identity.Fingerprint] = key.identity
	}

	opener := slowOpener{connecting: make(chan struct{}), giveUp: make(chan struct{})}
	router := newRouter(opener, service)
	answers := make(chan int)

	stop := func(person string) int {
		return send(t.Context(), router, identity.Identity{ID: person, TenantID: "tenant"}, http.MethodPost, target, keys[person].sign(http.MethodPost, target, testNow)).Code
	}
	hold := func(person string) {
		go func() { answers <- stop(person) }()

		<-opener.connecting
	}

	for range maxSessionsPerPerson {
		hold("ana")
	}

	assert.Equal(t, http.StatusTooManyRequests, stop("ana"))
	hold("bruno")

	opener.giveUp <- struct{}{}
	opener.giveUp <- struct{}{}
	assert.Equal(t, []int{http.StatusConflict, http.StatusConflict}, []int{<-answers, <-answers})

	hold("ana")
	close(opener.giveUp)

	for range maxSessionsPerPerson {
		<-answers
	}
}

func TestASpentSignatureIsKeptForAsLongAsItWouldBeAccepted(t *testing.T) {
	const target = "/devices/d1/containers/ab/terminal"

	ana := identity.Identity{ID: "ana", TenantID: "tenant"}
	key := newBrowserKey(t, "ana")
	now := clock.NewFixed(testNow)
	router := newRouterAt(now, &refusingOpener{}, key.enrolledIn("tenant"))
	signature := key.sign(http.MethodPost, target, testNow)

	require.Equal(t, http.StatusOK, send(t.Context(), router, ana, http.MethodPost, target, signature).Code)

	now.Advance(signatureWindow)
	assert.Contains(t, send(t.Context(), router, ana, http.MethodPost, target, signature).Body.String(), "already used")

	now.Advance(2 * time.Second)
	assert.Contains(t, send(t.Context(), router, ana, http.MethodPost, target, signature).Body.String(), "clock")
}

func TestAPersonNoPolicyAllowsOpensNoSession(t *testing.T) {
	ana := identity.Identity{ID: "ana", TenantID: "tenant"}
	key := newBrowserKey(t, "ana")
	service := key.enrolledIn("tenant")
	service.policies = nil
	opener := new(refusingOpener)
	router := newRouter(opener, service)

	for _, target := range []string{"/devices/d1/containers/ab/stop", "/devices/d1/containers/ab/terminal"} {
		rec := send(t.Context(), router, ana, http.MethodPost, target, key.sign(http.MethodPost, target, testNow))
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), "no container policy")
	}

	assert.Empty(t, opener.asked)
}

func TestAnyMemberListsEveryContainerAndWhatTheyMayDoWithIt(t *testing.T) {
	const view, run = models.ContainerView, models.ContainerExec

	labels := map[string]string{"team": "web"}
	policies := []models.ContainerPolicy{{Labels: labels, Operations: []models.ContainerOperation{run}}}
	service := &fakeService{
		hosts: []models.ContainerHost{{DeviceUID: "d1", DeviceName: "server-1", Online: true, CanConnect: true, Running: 1, Total: 2, Policies: policies}, {DeviceUID: "d2", DeviceName: "server-2", Total: 1}},
		containers: []models.Container{
			{ID: "aa", DeviceUID: "d1", Labels: labels},
			{ID: "bb", DeviceUID: "d1", Labels: labels, HostHold: "privileged mode"},
			{ID: "cc", DeviceUID: "d1", Labels: map[string]string{"team": "pay"}},
			{ID: "dd", DeviceUID: "d2", Labels: labels},
		},
	}
	router := newRouter(&refusingOpener{}, service)

	list := func(caller identity.Identity) []listedContainer {
		rec := send(t.Context(), router, caller, http.MethodGet, "/containers?search=web&state=running&device_uid=d1&page=2&per_page=5", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "44", rec.Header().Get("X-Total-Count"))

		var listed []listedContainer
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
		require.Len(t, listed, 4)

		return listed
	}

	observer := identity.Identity{ID: "ana", TenantID: "tenant", Role: authorizer.RoleObserver}
	listed := list(observer)
	assert.Equal(t, []string{"d1", "d2"}, service.on)
	assert.Equal(t, &requests.ContainerList{Page: 2, PerPage: 5, DeviceUID: "d1", State: "running", Search: "web"}, service.listed)
	assert.Equal(t, "server-1", listed[0].DeviceName)
	assert.True(t, listed[0].DeviceOnline)

	for i, wanted := range [][]models.ContainerOperation{{view, run}, {view}, {}, {}} {
		assert.Equal(t, wanted, listed[i].Operations, listed[i].ID)
		assert.Nil(t, listed[i].Labels, "labels can hold secrets")
	}

	assert.Equal(t, labels, list(identity.Identity{ID: "bia", TenantID: "tenant", Role: authorizer.RoleAdministrator})[0].Labels)
	list(identity.Identity{APIKey: "key", APIKeyID: "key-id", TenantID: "tenant", Role: authorizer.RoleOperator})
	assert.Equal(t, []models.Principal{
		{Kind: models.PrincipalUser, ID: "ana"}, {Kind: models.PrincipalUser, ID: "bia"}, {Kind: models.PrincipalAPIKey, ID: "key-id"},
	}, service.asking)

	assert.Equal(t, http.StatusBadRequest, send(t.Context(), router, observer, http.MethodGet, "/containers?state=weird", "").Code)

	var hosts []models.ContainerHost
	require.NoError(t, json.Unmarshal(send(t.Context(), router, observer, http.MethodGet, "/containers/hosts", "").Body.Bytes(), &hosts))
	require.Len(t, hosts, 2)
	assert.True(t, hosts[0].CanConnect)
	assert.False(t, hosts[1].CanConnect)
	assert.Empty(t, hosts[0].Policies, "the policies stay on the server")
}
