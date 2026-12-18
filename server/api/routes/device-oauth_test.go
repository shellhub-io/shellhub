package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

const (
	oauthUserID  = "11111111-1111-4111-1111-111111111111"
	tickedTenant = "00000000-0000-4000-0000-00000000aaaa"
	otherTenant  = "00000000-0000-4000-0000-00000000bbbb"
	oauthGrantID = "22222222-2222-4222-8222-222222222222"
	pairingCode  = "Y9BD55MV"
)

func asCLI(req *http.Request, tenant string) *http.Request {
	return identitytest.As(req, identity.Identity{ID: oauthUserID, TenantID: tenant, Role: authorizer.RoleOwner, OAuthGrantID: oauthGrantID})
}

func asConsole(req *http.Request) *http.Request {
	return identitytest.As(req, identity.Identity{ID: oauthUserID, TenantID: tickedTenant, Role: authorizer.RoleOwner})
}

func acceptPairingRequest(t *testing.T, tenant string) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/devices/pairing/"+pairingCode+"/accept", strings.NewReader(`{"tenant_id":"`+tenant+`"}`))
	req.Header.Set("Content-Type", "application/json")

	return req
}

func TestAnOAuthCallerAcceptsAPairingOnlyIntoTheNamespaceItActsIn(t *testing.T) {
	t.Run("into the namespace the request acts in", func(t *testing.T) {
		svc := servicemock.NewMockService(t)
		svc.On("AcceptDevicePairing", mock.Anything, oauthUserID, mock.Anything).Return(&models.DevicePairingAccepted{UID: "uid"}, nil).Once() //nolint:exhaustruct // the uid is what the handler returns

		rec := httptest.NewRecorder()
		newTestRouter(t, svc).ServeHTTP(rec, asCLI(acceptPairingRequest(t, tickedTenant), tickedTenant))

		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("into a namespace the grant does not cover", func(t *testing.T) {
		svc := servicemock.NewMockService(t)

		rec := httptest.NewRecorder()
		newTestRouter(t, svc).ServeHTTP(rec, asCLI(acceptPairingRequest(t, otherTenant), tickedTenant))

		assert.Equal(t, http.StatusForbidden, rec.Code, "the body names a namespace the request does not act in")
	})

	t.Run("acting in no namespace", func(t *testing.T) {
		svc := servicemock.NewMockService(t)

		rec := httptest.NewRecorder()
		newTestRouter(t, svc).ServeHTTP(rec, asCLI(acceptPairingRequest(t, otherTenant), ""))

		assert.Equal(t, http.StatusForbidden, rec.Code, "a token with several namespaces must name the one it acts in")
	})

	t.Run("a console session picks any namespace it belongs to", func(t *testing.T) {
		svc := servicemock.NewMockService(t)
		svc.On("AcceptDevicePairing", mock.Anything, oauthUserID, mock.Anything).Return(&models.DevicePairingAccepted{UID: "uid"}, nil).Once() //nolint:exhaustruct // the uid is what the handler returns

		rec := httptest.NewRecorder()
		newTestRouter(t, svc).ServeHTTP(rec, asConsole(acceptPairingRequest(t, otherTenant)))

		assert.Equal(t, http.StatusOK, rec.Code, "the service checks membership there, as before")
	})
}

func TestAnOAuthCallerPreviewsOnlyADeviceOfTheNamespaceItActsIn(t *testing.T) {
	resolve := func(t *testing.T, as func(*http.Request) *http.Request, preview *models.DeviceLoginCodePreview) int {
		t.Helper()

		svc := servicemock.NewMockService(t)
		svc.On("ResolveDeviceLoginCode", mock.Anything, oauthUserID, pairingCode).Return(preview, nil).Once()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices/login-code/"+pairingCode, nil)

		rec := httptest.NewRecorder()
		newTestRouter(t, svc).ServeHTTP(rec, as(req))

		return rec.Code
	}

	device := func(tenant string) *models.DeviceLoginCodePreview {
		return &models.DeviceLoginCodePreview{Kind: models.DeviceLoginCodeKindDevice, UID: "uid", Name: "db01", TenantID: tenant} //nolint:exhaustruct // the kind and tenant decide
	}

	pairing := &models.DeviceLoginCodePreview{Kind: models.DeviceLoginCodeKindPairing, Name: "web01"} //nolint:exhaustruct // a pairing names no namespace

	cli := func(tenant string) func(*http.Request) *http.Request {
		return func(req *http.Request) *http.Request { return asCLI(req, tenant) }
	}

	assert.Equal(t, http.StatusOK, resolve(t, cli(tickedTenant), device(tickedTenant)))
	assert.Equal(t, http.StatusNotFound, resolve(t, cli(tickedTenant), device(otherTenant)), "a device in a namespace the request does not act in reads as not found")
	assert.Equal(t, http.StatusNotFound, resolve(t, cli(""), device(tickedTenant)), "acting in no namespace, no device is shown")
	assert.Equal(t, http.StatusOK, resolve(t, cli(""), pairing), "a pairing names no namespace yet")
	assert.Equal(t, http.StatusOK, resolve(t, asConsole, device(otherTenant)), "a console session sees what membership allows, as before")
}
