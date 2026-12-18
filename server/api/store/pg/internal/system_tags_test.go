package internal

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
)

func TestEverySystemTagHasADeviceFact(t *testing.T) {
	for _, name := range models.SystemTags() {
		_, ok := SystemTagFact(name)
		assert.True(t, ok, name)
	}

	assert.Len(t, deviceFacts, len(models.SystemTags()))
}
