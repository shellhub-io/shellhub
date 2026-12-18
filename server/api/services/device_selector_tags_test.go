package services

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectorTagIDs(t *testing.T) {
	tags := []models.Tag{
		{ID: "env-id", Name: "env"},
		{ID: "site-id", Name: "site"},
		{ID: "os-id", Name: models.SystemTagOS, System: true},
	}

	t.Run("returns the ID of each name in order", func(t *testing.T) {
		ids, err := SelectorTagIDs(tags, []string{"site", "env"})
		require.NoError(t, err)
		assert.Equal(t, []string{"site-id", "env-id"}, ids)
	})

	t.Run("refuses a system tag", func(t *testing.T) {
		_, err := SelectorTagIDs(tags, []string{"env", models.SystemTagOS})
		assert.ErrorIs(t, err, ErrTagSystem)
	})

	t.Run("refuses a name no tag has", func(t *testing.T) {
		_, err := SelectorTagIDs(tags, []string{"rack"})
		assert.ErrorIs(t, err, ErrTagNameNotFound)
	})
}
