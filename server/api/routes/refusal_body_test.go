package routes_test

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers/handlerstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEveryRefusalCarriesABody fails when anything in the server module answers a refusal with no
// body. A refusal returns an error so the error handler renders one, and c.NoContent is left to
// the successes that genuinely carry nothing. It walks the whole module rather than this package,
// because the SSH surface registers its own handlers on the same router.
func TestEveryRefusalCarriesABody(t *testing.T) {
	files, err := sourcetest.Tree("../..")
	require.NoError(t, err)

	assert.Empty(t, handlerstest.BodylessRefusals(files),
		"these refuse a request without a body; return an error instead so the handler renders one")
}
