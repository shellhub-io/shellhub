package requests_test

import (
	"encoding/json"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/validator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContainerReportNamesItsContainers(t *testing.T) {
	for body, valid := range map[string]bool{
		`{"engine":{"name":"Docker"},"containers":[]}`:   true,
		`{"engine":{"name":"Docker"},"containers":null}`: false,
		`{"engine":{"name":"Docker"}}`:                   false,
	} {
		var report requests.ContainerReport
		require.NoError(t, json.Unmarshal([]byte(body), &report))

		assert.Equal(t, valid, validator.New().Struct(report) == nil, body)
	}
}
