package handlers

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/binding/bindingtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryStructNamingASourceNamesOneForEachField(t *testing.T) {
	problems, err := bindingtest.CheckTree("../../../../..")
	require.NoError(t, err)
	assert.Empty(t, problems)
}

func TestEveryRequestFieldHasAnUpperBound(t *testing.T) {
	problems, err := bindingtest.CheckBounds("../../../../..", bindingtest.Exemptions{
		"CursorPaginator.Size":            "Normalize clamps it to the page size limit",
		"CursorPaginator.After":           "ParseCursor refuses a cursor longer than any the server issues",
		"Filters.Raw":                     "Unmarshal refuses more than MaxFilterRawBytes",
		"Paginator.Page":                  "Normalize clamps it to MaxPage",
		"Paginator.PerPage":               "Normalize clamps it to MaxPerPage",
		"Sorter.By":                       "each list handler refuses a field outside its own with ValidateSorter",
		"UpdateProvisioningKey.ExpiresIn": "the service refuses a value outside 1 to 36500",
	})
	require.NoError(t, err)
	assert.Empty(t, problems)
}
