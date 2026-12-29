package http

import (
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/api/openapi/openapitest"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheSpecificationBoundsRequestsAsTheServerDoes(t *testing.T) {
	service := new(servicemocks.MockService)
	router := echo.New()
	d := dialer.NewDialer(dialer.NewManager(clock.New()), nil, nil)
	require.NoError(t, Register(router, routesmiddleware.NewAuthenticator(service), d, service, session.NewRegistry(), &Config{}))

	problems, err := openapitest.CheckRequests(t.Context(), "../../../openapi/spec", router, nil)
	require.NoError(t, err)
	assert.Empty(t, problems)
}
