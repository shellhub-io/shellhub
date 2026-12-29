package exec_test

import (
	"testing"

	"github.com/shellhub-io/shellhub/server/api/openapi/openapitest"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheSpecificationBoundsRequestsAsTheServerDoes(t *testing.T) {
	problems, err := openapitest.CheckRequests(authctx.WithMCPReplay(t.Context()), "../../../openapi/spec", newHarness(t).router, nil)
	require.NoError(t, err)
	assert.Empty(t, problems)
}
