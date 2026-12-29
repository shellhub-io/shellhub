package origin

import (
	"slices"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/shellhub-io/shellhub/server/api/pkg/origin/origintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var requestHeaderReaders = []string{
	"api/pkg/origin/origin.go:Resolve",
	"api/routes/mcp.go:mcpAPICall",
	"api/routes/middleware/authn.go:Resolve",
}

func TestOnlyDeclaredSitesNameAClientOrCredentialHeader(t *testing.T) {
	files, err := sourcetest.Tree("../../..")
	require.NoError(t, err)

	files = slices.DeleteFunc(files, func(file sourcetest.File) bool {
		return strings.HasPrefix(file.Path, "api/pkg/origin/origintest/")
	})

	assert.ElementsMatch(t, requestHeaderReaders, origintest.HeaderReaders(files), "a site names X-Real-IP, Forwarded, an X-Forwarded-* or X-API-Key header, or calls echo's Scheme, without being declared in requestHeaderReaders, or a declared one no longer does; read where the client came from through this package")
}
