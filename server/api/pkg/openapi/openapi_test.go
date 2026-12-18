package openapi

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const thingsSpec = `{
  "openapi": "3.0.3",
  "info": {"title": "things", "version": "1"},
  "paths": {
    "/api/things": {
      "get": {
        "responses": {
          "200": {
            "description": "a thing",
            "content": {"application/json": {"schema": {"type": "object"}}}
          },
          "202": {"description": "accepted", "content": {"text/plain": {}}},
          "204": {"description": "no content"},
          "304": {"description": "not modified"}
        }
      },
      "head": {
        "responses": {"200": {"description": "a thing"}}
      }
    }
  }
}`

func specFile(t *testing.T, content string) *url.URL {
	t.Helper()

	path := filepath.Join(t.TempDir(), "openapi.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return &url.URL{Scheme: "file", Path: path}
}

const responselessSpec = `{
  "openapi": "3.1.0",
  "info": {"title": "responseless", "version": "1"},
  "paths": {"/api/things": {"get": {}}}
}`

func patternsIn(node any, found map[string]bool) {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if pattern, ok := child.(string); ok && key == "pattern" {
				found[pattern] = true
			}

			patternsIn(child, found)
		}
	case []any:
		for _, child := range value {
			patternsIn(child, found)
		}
	}
}

func TestSpecPatternsCompileUnderGoRegexp(t *testing.T) {
	t.Parallel()

	found := map[string]bool{}
	spec := os.DirFS(filepath.Join("..", "..", "..", "..", "openapi", "spec"))
	require.NoError(t, fs.WalkDir(spec, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".yaml" {
			return err
		}

		data, err := fs.ReadFile(spec, path)
		if err != nil {
			return err
		}

		var doc any
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return err
		}

		patternsIn(doc, found)

		return nil
	}))
	require.NotEmpty(t, found)

	for pattern := range found {
		_, err := regexp.Compile(pattern)
		assert.NoError(t, err, pattern)
	}
}

func TestNewOpenAPIValidatorRefusesASchemaWithoutOperations(t *testing.T) {
	cases := []struct {
		name  string
		paths string
	}{
		{name: "no paths", paths: `{}`},
		{name: "a path without operations", paths: `{"/api/things": {}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := `{"openapi": "3.0.3", "info": {"title": "empty", "version": "1"}, "paths": ` + tc.paths + `}`

			validator, err := NewOpenAPIValidator(context.Background(), &OpenAPIValidatorConfig{SchemaPath: specFile(t, spec)})
			require.ErrorIs(t, err, ErrNoOperations)
			require.Nil(t, validator)
		})
	}
}

func TestValidateResponseSkipsWhatKinOpenAPIDoesNotCheck(t *testing.T) {
	cases := []struct {
		name        string
		spec        string
		method      string
		status      int
		contentType string
		body        string
		outcome     ValidationOutcome
		reason      string
	}{
		{
			name: "a HEAD response", spec: thingsSpec, method: http.MethodHead, status: http.StatusOK,
			outcome: OutcomeSkipped, reason: "kin-openapi does not check HEAD responses",
		},
		{
			name: "a 304 response", spec: thingsSpec, method: http.MethodGet, status: http.StatusNotModified,
			outcome: OutcomeSkipped, reason: "kin-openapi does not check 304 responses",
		},
		{
			name: "an operation without responses", spec: responselessSpec, method: http.MethodGet, status: http.StatusOK,
			outcome: OutcomeSkipped, reason: "the operation declares no responses",
		},
		{
			name: "a body the route declares no content for", spec: thingsSpec, method: http.MethodGet,
			status: http.StatusNoContent, contentType: "text/html", body: "<p>thing</p>",
			outcome: OutcomeSkipped, reason: "the route declares no content for status 204",
		},
		{
			name: "a body whose media type has no schema", spec: thingsSpec, method: http.MethodGet,
			status: http.StatusAccepted, contentType: "text/plain", body: "accepted",
			outcome: OutcomeSkipped, reason: `the route declares no schema for "text/plain"`,
		},
		{
			name: "an empty response the route declares no content for", spec: thingsSpec, method: http.MethodGet,
			status: http.StatusNoContent, outcome: OutcomePassed,
		},
		{
			name: "a checked response", spec: thingsSpec, method: http.MethodGet, status: http.StatusOK,
			contentType: "application/json", body: `{}`, outcome: OutcomePassed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			validator, err := NewOpenAPIValidator(context.Background(), &OpenAPIValidatorConfig{SchemaPath: specFile(t, tc.spec)})
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(context.Background(), tc.method, "http://localhost/api/things", nil)
			header := http.Header{}
			if tc.contentType != "" {
				header.Set("Content-Type", tc.contentType)
			}

			result := validator.ValidateResponse(req, &http.Response{StatusCode: tc.status, Header: header}, []byte(tc.body))
			require.Equal(t, tc.outcome, result.Outcome)
			require.Equal(t, tc.reason, result.Reason)
		})
	}
}
