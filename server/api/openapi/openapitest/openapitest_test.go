package openapitest_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/server/api/openapi/openapitest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const spec = `openapi: 3.0.3
info: {title: test, version: "1"}
paths:
  /things/{id}:
    put:
      parameters:
        - {name: id, in: path, required: true, schema: {type: string, maxLength: 36}}
        - {name: page, in: query, schema: {type: integer}}
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                name: {type: string, maxLength: 64}
                mode:
                  allOf:
                    - {type: string, enum: [fast, slow]}
                tags: {type: array, maxItems: 3, items: {type: string, maxLength: 255}}
                data: {type: string, format: byte, maxLength: 24}
                days: {type: integer, minimum: 1, maximum: 365}
                key: {type: string, format: uuid}
      responses: {"200": {description: ok}}
`

type matching struct {
	ID     string   `param:"uid" json:"-" validate:"required,max=36"`
	Page   int      `query:"page" json:"-"`
	Name   string   `json:"name" validate:"required,name"`
	Mode   string   `json:"mode" validate:"oneof=slow fast"`
	Tags   []string `json:"tags" validate:"max=3,dive,max=255"`
	Data   []byte   `json:"data" validate:"max=16"`
	Days   *int     `json:"days" validate:"omitempty,min=1,max=365"`
	Key    string   `json:"key" validate:"uuid"`
	Tenant string   `param:"tenant" json:"-" validate:"uuid"`
	Caller string   `identity:"id" json:"-"`
}

type differing struct {
	ID    string   `param:"uid" json:"-" validate:"required,max=64"`
	Name  string   `json:"name" validate:"max=20"`
	Mode  string   `json:"mode" validate:"oneof=slow fast idle"`
	Tags  []string `json:"tags" validate:"max=5,dive,max=10"`
	Data  []byte   `json:"data" validate:"max=32"`
	Days  int      `json:"days" validate:"min=0,max=30"`
	Extra string   `json:"extra" validate:"max=8"`
}

func check[T any](t *testing.T, exempt openapitest.Exemptions) []string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "openapi.yaml"), []byte(spec), 0o600))

	router := echo.New()
	router.PUT("/things/:uid", func(c *echo.Context) error {
		if caller, _ := identity.FromContext(c.Request().Context()); !caller.Admin {
			return echo.ErrForbidden
		}

		return c.Bind(new(T))
	})
	router.GET("/undocumented", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	problems, err := openapitest.CheckRequests(t.Context(), dir, router, exempt)
	require.NoError(t, err)

	return problems
}

func TestCheckRequestsAcceptsAMatchingRequest(t *testing.T) {
	assert.Empty(t, check[matching](t, nil))
}

func TestCheckRequestsReportsEachDifference(t *testing.T) {
	assert.Equal(t, []string{
		"PUT /things/:uid body.data: maxLength is 24, the server takes 44",
		"PUT /things/:uid body.days: minimum is 1, the server takes 0; maximum is 365, the server takes 30",
		"PUT /things/:uid body.extra: the specification does not document it",
		"PUT /things/:uid body.mode: enum is [fast slow], the server takes [fast idle slow]",
		"PUT /things/:uid body.name: maxLength is 64, the server takes 20",
		"PUT /things/:uid body.tags: maxItems is 3, the server takes 5",
		"PUT /things/:uid body.tags[]: maxLength is 255, the server takes 10",
		"PUT /things/:uid path.uid: maxLength is 36, the server takes 64",
	}, check[differing](t, nil))
}

func TestCheckRequestsExemptions(t *testing.T) {
	assert.NotContains(t,
		check[differing](t, openapitest.Exemptions{"PUT /things/:uid body.extra": "it is deprecated"}),
		"PUT /things/:uid body.extra: the specification does not document it",
	)
	assert.Equal(t,
		[]string{"PUT /things/:uid body.name: exempt without a reason, or without need"},
		check[matching](t, openapitest.Exemptions{"PUT /things/:uid body.name": "it differs"}),
	)
}

func TestCheckRequestsRefusesARouterThatBindsNothing(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "openapi.yaml"), []byte(spec), 0o600))

	_, err := openapitest.CheckRequests(t.Context(), dir, echo.New(), nil)
	require.Error(t, err)
}
