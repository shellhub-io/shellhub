package openapi_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func specDir(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok, "runtime.Caller failed")

	repoRoot := filepath.Join(filepath.Dir(file), "..", "..", "..")

	return filepath.Join(repoRoot, "openapi", "spec")
}

// TestGetSessionsAdvertisesFilterQueryParameter verifies that the GET /api/sessions
// OpenAPI path definition advertises a filterQuery parameter, mirroring the
// pattern already used by GET /api/devices.
func TestGetSessionsAdvertisesFilterQueryParameter(t *testing.T) {
	dir := specDir(t)
	sessionsPath := filepath.Join(dir, "paths", "api@sessions.yaml")
	filterRef := filepath.Join(dir, "components", "parameters", "query", "filterQuery.yaml")

	_, err := os.Stat(filterRef)
	require.NoError(t, err, "filterQuery.yaml component file should exist at %s", filterRef)

	data, err := os.ReadFile(sessionsPath) //nolint:gosec // path is constructed from runtime.Caller, not user input.
	require.NoError(t, err, "should be able to read %s", sessionsPath)

	var spec map[string]any
	require.NoError(t, yaml.Unmarshal(data, &spec), "api@sessions.yaml must be valid YAML")

	getOp, ok := spec["get"].(map[string]any)
	require.True(t, ok, "spec must have a 'get' operation")

	params, ok := getOp["parameters"].([]any)
	require.True(t, ok, "get operation must have a 'parameters' list")

	const wantRef = "../components/parameters/query/filterQuery.yaml"

	found := false

	for _, p := range params {
		entry, ok := p.(map[string]any)
		if !ok {
			continue
		}

		if ref, ok := entry["$ref"].(string); ok && ref == wantRef {
			found = true

			break
		}
	}

	assert.True(t, found, "GET /api/sessions parameters should include $ref: %s", wantRef)
}

// TestTheSpecificationIsValid fails on a specification kin-openapi refuses, an example outside the
// limits of its own schema included. A server set to validate its responses loads it, and does not
// start when it is refused.
func TestTheSpecificationIsValid(t *testing.T) {
	loader := &openapi3.Loader{Context: t.Context(), IsExternalRefsAllowed: true}

	doc, err := loader.LoadFromFile(filepath.Join(specDir(t), "openapi.yaml"))
	require.NoError(t, err)
	require.NoError(t, doc.Validate(t.Context()))
}
