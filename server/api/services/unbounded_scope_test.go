package services

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var unboundedScopeSites = []string{
	"api/pkg/gateway/context.go:AdminOrScope",
	"api/pkg/gateway/route.go:resolveScope",
	"api/services/auth.go:AuthAPIKey",
	"api/services/auth.go:AuthDeviceToken",
	"api/services/auth.go:provisioningKeyTenant",
	"api/services/device-pairing.go:acceptedDevicePairing",
	"api/services/device.go:lockDeviceAcceptance",
	"api/services/heartbeat.go:flush",
	"api/services/session.go:CreateSession",
	"api/services/task.go:DeviceCleanup",
	"api/services/task.go:DevicePresenceSweep",
	"api/services/task.go:EphemeralCleanup",
	"api/store/pg/session.go:SessionCreate",
	"ssh/http/handlers.go:resolveDevice",
	"ssh/server/jump.go:lookupJumpDevice",
	"ssh/session/session.go:NewSession",
	"ssh/web/session.go:getAuth",
}

var unboundedScope = mock.MatchedBy(func(sc scope.Scope) bool { return sc.Kind() == scope.KindUnbounded })

func TestUnboundedScopesAreBuiltOnlyAtDeclaredSites(t *testing.T) {
	files, err := sourcetest.Tree("../..")
	require.NoError(t, err)

	files = slices.DeleteFunc(files, func(file sourcetest.File) bool {
		return strings.HasPrefix(file.Path, "api/store/storetest/")
	})

	sites := sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		call, ok := node.(*ast.CallExpr)

		return ok && sourcetest.IsSelector(call.Fun, "scope", "NewUnbounded")
	})

	assert.ElementsMatch(t, unboundedScopeSites, sites, "a function builds a scope spanning every namespace without being declared in unboundedScopeSites, or a declared one no longer does")
}
