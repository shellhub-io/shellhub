package services

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectorTags(t *testing.T) {
	tags := []models.Tag{
		{ID: "env-id", Name: "env"},
		{ID: "site-id", Name: "site"},
		{ID: "os-id", Name: models.SystemTagOS, System: true},
	}

	t.Run("returns each tag in order, with the value its entry names", func(t *testing.T) {
		selected, err := SelectorTags(tags, []string{"site=lisbon", "env"})
		require.NoError(t, err)
		assert.Equal(t, models.Taggable{
			TagIDs: []string{"site-id", "env-id"},
			Tags:   []models.Tag{{ID: "site-id", Name: "site", Value: new("lisbon")}, {ID: "env-id", Name: "env"}},
		}, selected)
	})

	t.Run("refuses a system tag, with or without a value", func(t *testing.T) {
		_, err := SelectorTags(tags, []string{"env", models.SystemTagOS})
		require.ErrorIs(t, err, ErrTagSystem)

		_, err = SelectorTags(tags, []string{models.SystemTagOS + "=linux"})
		require.ErrorIs(t, err, ErrTagSystem)
	})

	t.Run("refuses a name no tag has", func(t *testing.T) {
		_, err := SelectorTags(tags, []string{"rack=2"})
		assert.ErrorIs(t, err, ErrTagNameNotFound)
	})

	t.Run("refuses a tag named twice, whatever the values", func(t *testing.T) {
		_, err := SelectorTags(tags, []string{"site=lisbon", "site=porto"})
		require.ErrorIs(t, err, ErrTagSelectedTwice)

		_, err = SelectorTags(tags, []string{"site", "site=porto"})
		require.ErrorIs(t, err, ErrTagSelectedTwice)
	})
}
