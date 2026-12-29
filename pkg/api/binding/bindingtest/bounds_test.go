package bindingtest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/binding/bindingtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boundsOf(t *testing.T, dir, source string, exempt bindingtest.Exemptions) []string {
	t.Helper()

	path := filepath.Join(t.TempDir(), dir)
	require.NoError(t, os.Mkdir(path, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(path, "request.go"), []byte("package "+dir+"\n\n"+source), 0o600))

	problems, err := bindingtest.CheckBounds(filepath.Dir(path), exempt)
	require.NoError(t, err)

	return problems
}

func TestCheckBounds(t *testing.T) {
	cases := []struct {
		name    string
		field   string
		problem string
	}{
		{name: "a string without a rule", field: "F string `json:\"f\"`", problem: "has no upper bound on its length"},
		{name: "a string a format does not bound", field: "F string `json:\"f\" validate:\"required,email\"`", problem: "has no upper bound on its length"},
		{name: "a string with a maximum", field: "F string `json:\"f\" validate:\"max=64\"`"},
		{name: "a string a named rule bounds", field: "F string `json:\"f\" validate:\"uuid\"`"},
		{name: "a hostname of one label", field: "F string `json:\"f\" validate:\"hostname_rfc1123,excludes=.\"`"},
		{name: "a hostname of any number of labels", field: "F string `json:\"f\" validate:\"hostname_rfc1123\"`", problem: "has no upper bound on its length"},
		{name: "alternatives that all bound", field: "F string `json:\"f\" validate:\"uuid|ip\"`"},
		{name: "alternatives of which one does not", field: "F string `json:\"f\" validate:\"uuid|email\"`", problem: "has no upper bound on its length"},
		{name: "a path parameter", field: "F string `param:\"f\" json:\"-\"`", problem: "has no upper bound on its length"},
		{name: "the caller's identity", field: "F string `identity:\"id\" json:\"-\"`"},
		{name: "a field the handler fills", field: "F string `json:\"-\"`"},
		{name: "a boolean", field: "F *bool `json:\"f\"`"},
		{name: "a time", field: "F time.Time `json:\"f\"`"},
		{name: "a type of another package", field: "F models.Status `json:\"f\"`", problem: "has no upper bound on its length"},
		{name: "a named string", field: "F Named `json:\"f\"`", problem: "has no upper bound on its length"},
		{name: "a number without a maximum", field: "F *int `json:\"f\" validate:\"min=0\"`", problem: "has no maximum"},
		{name: "a number without a minimum", field: "F int `json:\"f\" validate:\"max=10\"`", problem: "has no minimum"},
		{name: "an unsigned number with a maximum", field: "F uint `json:\"f\" validate:\"max=10\"`"},
		{name: "a slice without a count", field: "F []string `json:\"f\" validate:\"dive,max=64\"`", problem: "has no upper bound on its count"},
		{name: "a slice of unbounded elements", field: "F []string `json:\"f\" validate:\"max=3\"`", problem: "its elements: has no upper bound on its length"},
		{name: "a bounded slice", field: "F []string `json:\"f\" validate:\"max=3,dive,max=64\"`"},
		{name: "bytes", field: "F []byte `json:\"f\" validate:\"max=64\"`"},
		{name: "structs no rule reaches", field: "F []Nested `json:\"f\" validate:\"max=3\"`", problem: "has elements no rule reaches without dive"},
		{name: "structs reached", field: "F []Nested `json:\"f\" validate:\"max=3,dive\"`"},
		{name: "a map of unbounded keys", field: "F map[string]bool `json:\"f\" validate:\"max=3\"`", problem: "its keys: has no upper bound on its length"},
		{name: "a map of unbounded values", field: "F map[string]string `json:\"f\" validate:\"max=3,dive,keys,max=64,endkeys\"`", problem: "its values: has no upper bound on its length"},
		{name: "a bounded map", field: "F map[string]string `json:\"f\" validate:\"max=3,dive,keys,max=64,endkeys,max=64\"`"},
		{name: "any value", field: "F any `json:\"f\" validate:\"max=64\"`", problem: "holds any value, which no rule bounds"},
		{name: "a type that decodes itself", field: "F Decoder `json:\"f\"`", problem: "decodes itself, which no rule bounds"},
		{name: "a struct declared in place", field: "F struct{ G string `json:\"g\"` } `json:\"f\"`", problem: "G: has no upper bound on its length"},
	}

	const types = `
type Named string

type Nested struct {
	B bool ` + "`json:\"b\"`" + `
}

type Decoder struct{}

func (d *Decoder) UnmarshalJSON([]byte) error { return nil }
`

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := boundsOf(t, "requests", "type Request struct {\n\t"+tc.field+"\n}\n"+types, nil)

			if tc.problem == "" {
				assert.Empty(t, problems)

				return
			}

			require.Len(t, problems, 1)
			assert.Contains(t, problems[0], "Request.F: "+tc.problem)
		})
	}
}

func TestCheckBoundsReachesARequestDeclaredAnywhere(t *testing.T) {
	const handler = "func handle() {\n\tvar data struct {\n\t\tUID string `param:\"uid\" json:\"-\"`\n\t}\n\t_ = data\n}\n"

	problems := boundsOf(t, "routes", handler, nil)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "struct.UID: has no upper bound on its length")

	assert.Empty(t, boundsOf(t, "responses", "type Response struct {\n\tName string `json:\"name\"`\n}\n", nil))
}

func TestCheckBoundsExemptions(t *testing.T) {
	const request = "type Request struct {\n\tF string `json:\"f\"`\n}\n"

	assert.Empty(t, boundsOf(t, "requests", request, bindingtest.Exemptions{"Request.F": "the service caps it"}))
	assert.Len(t, boundsOf(t, "requests", request, bindingtest.Exemptions{"Request.F": ""}), 2)
	assert.Equal(t,
		[]string{"Request.G: exempt without a reason, or without need"},
		boundsOf(t, "requests", request, bindingtest.Exemptions{"Request.F": "the service caps it", "Request.G": "gone"}),
	)
}

func TestCheckBoundsReadsARequestsPackageGivenAsTheRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "requests")
	require.NoError(t, os.Mkdir(root, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "request.go"), []byte("package requests\n\ntype R struct {\n\tF string `json:\"f\"`\n}\n"), 0o600))

	problems, err := bindingtest.CheckBounds(root, nil)
	require.NoError(t, err)

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "R.F: has no upper bound on its length")
}
