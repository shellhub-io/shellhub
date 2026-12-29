package routes_test

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/server/api/openapi/openapitest"
	"github.com/shellhub-io/shellhub/server/api/routes"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheSpecificationBoundsRequestsAsTheServerDoes(t *testing.T) {
	router, err := routes.NewRouter(new(mocks.MockService), routes.WithEdition(envs.Community))
	require.NoError(t, err)

	problems, err := openapitest.CheckRequests(t.Context(), "../../../openapi/spec", router, openapitest.Exemptions{
		"PATCH /api/devices/:uid/:status path.status": "the handler maps the action the path names to the status it checks",
	})
	require.NoError(t, err)
	assert.Empty(t, problems)
}
